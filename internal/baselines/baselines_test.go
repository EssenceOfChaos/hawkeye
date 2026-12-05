package baselines

import (
	"testing"
	"time"

	"hawkeye/internal/rollups"
)

// hist puts n response times of ms each into a histogram.
func hist(ms, n int) []int32 {
	h := make([]int32, rollups.HistBuckets)
	h[rollups.Bucket(ms)] += int32(n)
	return h
}

func TestQuantileStaysInsideTheBucket(t *testing.T) {
	for _, ms := range []int{0, 5, 10, 47, 200, 1500, 29000} {
		var h Hist
		h.Add(hist(ms, 100))
		b := rollups.Bucket(ms)
		lo, hi := 0, rollups.BucketEdges[0]
		if b > 0 {
			lo = rollups.BucketEdges[b-1]
		}
		if b < len(rollups.BucketEdges) {
			hi = rollups.BucketEdges[b]
		}
		for _, q := range []float64{0.01, 0.5, 0.9, 1} {
			if got := h.Quantile(q); got < lo || got > hi {
				t.Errorf("%d ms, q %.2f: %d is outside its bucket [%d, %d]", ms, q, got, lo, hi)
			}
		}
	}
	var empty Hist
	if got := empty.Quantile(0.9); got != 0 {
		t.Fatalf("an empty histogram's p90 is %d, want 0", got)
	}
	var last Hist
	last.Add(hist(50000, 3))
	if got := last.Quantile(0.5); got != rollups.BucketEdges[len(rollups.BucketEdges)-1] {
		t.Fatalf("the open last bucket gives %d, want its lower edge", got)
	}
}

func TestQuantileSplitsAMixture(t *testing.T) {
	var h Hist
	h.Add(hist(100, 80)) // 80% around 100 ms
	h.Add(hist(900, 20)) // 20% around 900 ms
	if p50 := h.Quantile(0.5); p50 < 93 || p50 > 116 {
		t.Errorf("p50 %d, want about 100", p50)
	}
	if p90 := h.Quantile(0.9); p90 < 867 || p90 > 1084 {
		t.Errorf("p90 %d, want about 900", p90)
	}
	if h.Quantile(0.5) > h.Quantile(0.9) || h.Quantile(0.9) > h.Quantile(0.99) {
		t.Error("quantiles must not decrease")
	}
}

func TestLimit(t *testing.T) {
	cases := []struct{ p90, want int }{
		{0, 150},       // nothing below the floor: p90 + 150, still above the 100 ms minimum
		{40, 190},      // a fast API: the 150 ms floor, not 60 ms
		{300, 450},     // 1.5 × 300 = 450 = 300 + 150
		{1000, 1500},   // 1.5 ×
		{50000, 60000}, // clamped to the most a threshold may be
	}
	for _, c := range cases {
		if got := Limit(c.p90); got != c.want {
			t.Errorf("Limit(%d) = %d, want %d", c.p90, got, c.want)
		}
	}
}

func at(day, hour int) time.Time { return time.Date(2026, 11, day, hour, 0, 0, 0, time.UTC) }

func TestLearnFollowsTheTimeOfDay(t *testing.T) {
	var hours []Hour
	for day := 1; day <= 7; day++ {
		for h := range 24 {
			ms := 100
			if h >= 9 && h < 17 { // busy during the day
				ms = 600
			}
			hours = append(hours, Hour{At: at(day, h), Hist: hist(ms, 60)})
		}
	}
	p := Learn(hours)
	if p.Checks != 7*24*60 {
		t.Fatalf("checks %d, want %d", p.Checks, 7*24*60)
	}
	if !p.First.Equal(at(1, 0)) {
		t.Fatalf("first %s", p.First)
	}
	if p.P90[3] > 116 || p.P90[13] < 555 {
		t.Fatalf("p90 at 03:00 is %d and at 13:00 %d: the profile should follow the day", p.P90[3], p.P90[13])
	}
	// Neighboring hours are pooled: 08:00 sees 09:00's busy responses in its tail.
	if p.P90[8] < 555 {
		t.Fatalf("p90 at 08:00 is %d: 09:00 should be pooled in", p.P90[8])
	}
	for h := range 24 {
		if p.Limit[h] != Limit(p.P90[h]) || p.P50[h] > p.P90[h] {
			t.Fatalf("hour %d: p50 %d, p90 %d, limit %d", h, p.P50[h], p.P90[h], p.Limit[h])
		}
	}
}

func TestLearnFallsBackToTheWholeWindowForSparseHours(t *testing.T) {
	var hours []Hour
	for day := 1; day <= 4; day++ {
		for h := range 24 {
			ms, n := 100, 60
			if h >= 2 && h <= 4 { // hardly checked overnight, and slow when it is
				ms, n = 2000, 1
			}
			hours = append(hours, Hour{At: at(day, h), Hist: hist(ms, n)})
		}
	}
	p := Learn(hours)
	// 03:00 pools 02:00 to 04:00: 12 checks, all slow but too few to trust, so it gets the whole window's values.
	var all Hist
	for _, h := range hours {
		all.Add(h.Hist)
	}
	if p.P90[3] != all.Quantile(0.9) || p.P50[3] != all.Quantile(0.5) || p.P90[3] > 116 {
		t.Fatalf("03:00 has p50 %d and p90 %d, want the whole window's %d and %d", p.P50[3], p.P90[3], all.Quantile(0.5), all.Quantile(0.9))
	}
	// Midnight pools 23:00, 00:00 and 01:00 (wrapping around the day).
	if p.P90[0] > 116 {
		t.Fatalf("p90 at 00:00 is %d", p.P90[0])
	}
}

func TestLearnWithNothing(t *testing.T) {
	p := Learn([]Hour{{At: at(1, 0), Hist: make([]int32, rollups.HistBuckets)}})
	if p.Checks != 0 || !p.First.IsZero() {
		t.Fatalf("%+v", p)
	}
}

func TestReadyNeedsThreeDaysAndEnoughChecks(t *testing.T) {
	to := at(10, 0)
	cases := []struct {
		name   string
		first  time.Time
		checks int
		want   bool
	}{
		{"enough", to.Add(-80 * time.Hour), 5000, true},
		{"exactly three days", to.Add(-72 * time.Hour), MinChecks, true},
		{"too new", to.Add(-71 * time.Hour), 5000, false},
		{"too few checks", to.Add(-200 * time.Hour), MinChecks - 1, false},
		{"nothing", time.Time{}, 0, false},
	}
	for _, c := range cases {
		if got := Ready(Profile{Checks: c.checks, First: c.first}, to); got != c.want {
			t.Errorf("%s: Ready = %v, want %v", c.name, got, c.want)
		}
	}
}
