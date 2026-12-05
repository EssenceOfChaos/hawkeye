// Package baselines learns how fast each monitor usually responds at each UTC hour of the day, for "slower than usual" alerts
// (docs/plan-anomaly-baselines.md).
//
// A Job adds up the hourly response-time histograms (check_rollups.ms_hist) of up to the last 14 days into a profile of 24 hours, and stores each
// hour's p50, p90 and alert limit in monitor_baselines. It reads totals only, never individual results, so it stays cheap at any check interval.
package baselines

import (
	"math"
	"time"

	"hawkeye/internal/rollups"
)

const (
	// Window is how far back a baseline learns from, at most: the plan's history window when that is shorter (7 days on Free).
	Window = 14 * 24 * time.Hour
	// MinSpan and MinChecks are how much a baseline needs before it may alert: response times from at least 3 days ago, and 500 of them.
	MinSpan   = 72 * time.Hour
	MinChecks = 500
	// SlowChecks is how many successful checks in a row above the limit confirm a "slower than usual" slowdown, and at or under it end one, by
	// default: more than a fixed threshold's 3, because a learned limit is less certain than one the customer chose.
	SlowChecks = 5
	// MinHourChecks is how many checks an hour of the day needs (pooled with its neighbors) to get values of its own; with fewer it takes the whole
	// window's values.
	MinHourChecks = 50

	// The alert limit: responses are unusual above 1.5 times the usual slow end (p90), and at least 150 ms above it, so a 40 ms API taking 90 ms
	// is not called slow. Clamped to the range a fixed threshold may have (monitors.MinSlowThresholdMs to MaxSlowThresholdMs).
	limitFactor  = 1.5
	limitFloorMs = 150
	limitMinMs   = 100
	limitMaxMs   = 60000
)

// Hist is a response-time histogram over rollups.BucketEdges, added up from hourly totals.
type Hist [rollups.HistBuckets]int64

// Add adds one hour's ms_hist.
func (h *Hist) Add(counts []int32) {
	for i := 0; i < len(counts) && i < len(h); i++ {
		h[i] += int64(counts[i])
	}
}

func (h *Hist) addHist(o *Hist) {
	for i := range h {
		h[i] += o[i]
	}
}

// Total is the number of response times in the histogram.
func (h *Hist) Total() int64 {
	var n int64
	for _, c := range h {
		n += c
	}
	return n
}

// Quantile estimates the response time below which a fraction q of the histogram's falls, in milliseconds (0 when it is empty). Within a bucket
// it interpolates on the log scale the buckets use (linearly in the first bucket, from 0 to 10 ms); in the open last bucket it gives the bucket's
// lower edge.
func (h *Hist) Quantile(q float64) int {
	total := h.Total()
	if total == 0 {
		return 0
	}
	target := q * float64(total)
	var cum int64
	for i, c := range h {
		if c == 0 || float64(cum+c) < target {
			cum += c
			continue
		}
		frac := max(0, min(1, (target-float64(cum))/float64(c)))
		switch {
		case i == 0:
			return int(math.Round(frac * float64(rollups.BucketEdges[0])))
		case i == len(h)-1:
			return rollups.BucketEdges[i-1]
		default:
			lo, hi := float64(rollups.BucketEdges[i-1]), float64(rollups.BucketEdges[i])
			return int(math.Round(lo * math.Pow(hi/lo, frac)))
		}
	}
	return rollups.BucketEdges[len(rollups.BucketEdges)-1] // q > 1
}

// Limit is the alert limit for an hour whose usual slow end (p90) is p90 ms.
func Limit(p90 int) int {
	l := max(int(math.Round(limitFactor*float64(p90))), p90+limitFloorMs)
	return max(limitMinMs, min(limitMaxMs, l))
}

// Hour is one hour of a monitor's totals outside maintenance.
type Hour struct {
	At   time.Time // the start of the UTC hour
	Hist []int32   // its ms_hist
}

// Profile is what a monitor's response times usually are at each UTC hour of the day.
type Profile struct {
	P50, P90, Limit [24]int
	Checks          int       // successful checks learned from
	First           time.Time // the oldest hour with response times (zero when none)
}

// Learn builds a profile from hours of totals. Each hour of the day pools itself with the hours either side (wrapping around midnight), which
// smooths the profile; an hour of the day with fewer than MinHourChecks pooled checks takes the whole window's values.
func Learn(hours []Hour) Profile {
	var byHour [24]Hist
	var all Hist
	var p Profile
	for _, h := range hours {
		var one Hist
		one.Add(h.Hist)
		n := one.Total()
		if n == 0 {
			continue
		}
		at := h.At.UTC()
		byHour[at.Hour()].addHist(&one)
		all.addHist(&one)
		if p.First.IsZero() || at.Before(p.First) {
			p.First = at
		}
	}
	p.Checks = int(all.Total())
	for h := range 24 {
		var pooled Hist
		for _, d := range []int{23, 0, 1} { // h-1, h, h+1
			pooled.addHist(&byHour[(h+d)%24])
		}
		if pooled.Total() < MinHourChecks {
			pooled = all
		}
		p.P50[h], p.P90[h] = pooled.Quantile(0.5), pooled.Quantile(0.9)
		p.Limit[h] = Limit(p.P90[h])
	}
	return p
}

// Ready reports whether a profile has enough behind it to alert on: response times from at least MinSpan before to (the end of the totals it
// was learned from), and at least MinChecks of them.
func Ready(p Profile, to time.Time) bool {
	return p.Checks >= MinChecks && !p.First.IsZero() && to.Sub(p.First) >= MinSpan
}
