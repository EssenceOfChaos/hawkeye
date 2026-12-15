package baselines

import (
	"testing"
	"time"
)

func TestUsualFor(t *testing.T) {
	now := time.Date(2026, 12, 15, 14, 30, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time { t := now.Add(-d); return &t }
	hours := func(base int) []int {
		v := make([]int, 24)
		for i := range v {
			v[i] = base + i
		}
		return v
	}
	ready := Baseline{Status: "ready", WindowFrom: ago(10 * 24 * time.Hour), Checks: 9000, P50: hours(100), P90: hours(400), Limit: hours(700)}
	frozen := ready
	frozen.Status = "frozen"
	for name, c := range map[string]struct {
		b        Baseline
		found    bool
		interval int
		regions  int
		status   string
		days     int // 0: none
		p50      int // 0: none
	}{
		"no row yet":                {Baseline{}, false, 60, 1, "learning", 3, 0},
		"a day in, 400 checks":      {Baseline{Status: "learning", WindowFrom: ago(24 * time.Hour), Checks: 400}, true, 60, 1, "learning", 2, 0},
		"long enough, short checks": {Baseline{Status: "learning", WindowFrom: ago(4 * 24 * time.Hour), Checks: 100}, true, 300, 1, "learning", 2, 0},
		"no window yet":             {Baseline{Status: "learning"}, true, 60, 1, "learning", 3, 0},
		"almost there":              {Baseline{Status: "learning", WindowFrom: ago(71 * time.Hour), Checks: 499}, true, 60, 1, "learning", 1, 0},
		"ready":                     {ready, true, 60, 1, "ready", 0, 114},
		"frozen reads as ready":     {frozen, true, 60, 1, "ready", 0, 114},
		// 400 checks short at 300 s is 2 days from one location, under 1 from three (each location's checks count), so the span decides: 1.
		"three locations": {Baseline{Status: "learning", WindowFrom: ago(48 * time.Hour), Checks: 100}, true, 300, 3, "learning", 1, 0},
	} {
		u := UsualFor(c.b, c.found, now, c.interval, c.regions)
		if u.Status != c.status {
			t.Errorf("%s: status %q", name, u.Status)
		}
		switch {
		case c.days == 0 && u.DaysLeft != nil:
			t.Errorf("%s: days left %d, want none", name, *u.DaysLeft)
		case c.days != 0 && (u.DaysLeft == nil || *u.DaysLeft != c.days):
			t.Errorf("%s: days left %v, want %d", name, u.DaysLeft, c.days)
		}
		switch {
		case c.p50 == 0 && (u.P50Ms != nil || u.P90Ms != nil || u.LimitMs != nil || u.P50ByHour != nil):
			t.Errorf("%s: values without a baseline: %+v", name, u)
		case c.p50 != 0 && (u.P50Ms == nil || *u.P50Ms != c.p50 || *u.P90Ms != 414 || *u.LimitMs != 714 || len(u.P50ByHour) != 24 || len(u.P90ByHour) != 24 || u.P90ByHour[23] != 423):
			t.Errorf("%s: the hour's values (index 14): %+v", name, u)
		}
	}
}

func TestMaxIntervalSeconds(t *testing.T) {
	for _, c := range []struct{ days, regions, want int }{
		{90, 1, 2419}, // 14 days / 500 checks
		{7, 1, 1209},  // Free keeps 7 days
		{90, 3, 7257}, // each location's checks count
		{90, 0, 2419}, // no locations chosen: the primary server
	} {
		if got := MaxIntervalSeconds(c.days, c.regions); got != c.want {
			t.Errorf("%d days, %d regions: %d, want %d", c.days, c.regions, got, c.want)
		}
	}
}
