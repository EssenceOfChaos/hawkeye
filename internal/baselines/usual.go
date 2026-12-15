package baselines

import (
	"math"
	"time"
)

// Usual is what a customer sees of a monitor's baseline: whether it is still learning, and what is usual now and at each hour.
type Usual struct {
	Status  string `json:"status"` // learning or ready (a baseline frozen while a slowdown is open reads as ready)
	P50Ms   *int   `json:"p50_ms"` // the current UTC hour's usual range and alert limit; null while there are no values
	P90Ms   *int   `json:"p90_ms"`
	LimitMs *int   `json:"limit_ms"`
	// DaysLeft: while learning, about how many days until it can alert (at least 1).
	DaysLeft *int `json:"learning_days_left,omitempty"`
	// P50ByHour and P90ByHour: 24 values each, index = UTC hour of the day; absent while there are no values.
	P50ByHour []int `json:"p50_by_hour,omitempty"`
	P90ByHour []int `json:"p90_by_hour,omitempty"`
}

// UsualFor describes baseline b (found false: the monitor has none yet) at now, for a monitor checked every intervalSeconds from regions
// locations (0: the primary server only); each location's checks count toward MinChecks.
func UsualFor(b Baseline, found bool, now time.Time, intervalSeconds, regions int) Usual {
	u := Usual{Status: "learning"}
	if found && (b.Status == "ready" || b.Status == "frozen") {
		u.Status = "ready"
	}
	if found && len(b.P50) == 24 && len(b.P90) == 24 && len(b.Limit) == 24 {
		h := now.UTC().Hour()
		p50, p90, limit := b.P50[h], b.P90[h], b.Limit[h]
		u.P50Ms, u.P90Ms, u.LimitMs = &p50, &p90, &limit
		u.P50ByHour, u.P90ByHour = b.P50, b.P90
	}
	if u.Status == "learning" {
		// Learning ends when both are met: MinSpan of results, and MinChecks of them.
		span := MinSpan
		if found && b.WindowFrom != nil {
			span -= now.Sub(*b.WindowFrom)
		}
		checks := 0
		if c := MinChecks - b.Checks; c > 0 {
			checks = c
		}
		left := max(span, time.Duration(checks)*time.Duration(intervalSeconds)*time.Second/time.Duration(max(1, regions)))
		days := max(1, int(math.Ceil(left.Hours()/24)))
		u.DaysLeft = &days
	}
	return u
}

// MaxIntervalSeconds is the longest check interval at which a monitor can learn what's usual: MinChecks successful checks within the window a
// baseline learns from (Window, or the plan's history of retentionDays when shorter). Each location's checks count, so more locations allow more.
func MaxIntervalSeconds(retentionDays, regions int) int {
	window := min(Window, time.Duration(retentionDays)*24*time.Hour)
	return int(window.Seconds()) * max(1, regions) / MinChecks
}
