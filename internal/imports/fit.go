package imports

import (
	"fmt"
	"slices"
	"time"

	"hawkeye/internal/plans"
)

// MaxPriceAge is how long after another service's prices were checked an import still compares them: past it, they may be out of date, so it
// says nothing.
const MaxPriceAge = 90 * 24 * time.Hour

// Fits reports whether plan holds all of p, a preview mapped for that plan: no check faster than the plan allows, port checks and maintenance
// windows only where the plan has them, and the monitors, status pages and status page domains (pageDomains, the ones the other service has)
// within its limits. pausedWindows are the refs of windows that are paused there: they don't move on any plan, so they need none. monitors is
// the number the import would create (paused ones too, as they count toward the limit).
func Fits(p Preview, plan plans.Plan, pageDomains int, pausedWindows map[string]bool) (monitors int, ok bool) {
	for _, q := range p.Questions {
		if q.Reason == ReasonIntervalBelowPlan {
			return 0, false
		}
	}
	pages := 0
	for _, it := range p.Items {
		for _, ch := range it.Changes {
			if ch.Reason == ReasonPortNeedsPlan || ch.Reason == ReasonMaintenanceNeedsPlan && !pausedWindows[it.Ref] {
				return 0, false
			}
		}
		if it.Outcome == OutcomeCantMove {
			continue
		}
		switch it.Kind {
		case KindMonitor:
			monitors++
		case KindStatusPage:
			pages++
		}
	}
	within := func(limit, used int) bool { return limit < 0 || used <= limit }
	return monitors, within(plan.MaxMonitors, monitors) && within(plan.MaxStatusPages, pages) && pageDomains <= plan.MaxStatusPageDomains
}

// CheapestFit is the cheapest of ps that fit accepts, and the monitors it counted.
func CheapestFit(ps []plans.Plan, fit func(plans.Plan) (int, bool)) (plan plans.Plan, monitors int, ok bool) {
	byPrice := slices.Clone(ps)
	slices.SortStableFunc(byPrice, func(x, y plans.Plan) int { return x.MonthlyPriceCents - y.MonthlyPriceCents })
	for _, p := range byPrice {
		if n, ok := fit(p); ok {
			return p, n, true
		}
	}
	return plans.Plan{}, 0, false
}

// Dollars writes cents as whole dollars when they are whole ("$19"), as the comparison pages do, and with cents otherwise.
func Dollars(cents int) string {
	if cents%100 == 0 {
		return fmt.Sprintf("$%d", cents/100)
	}
	return fmt.Sprintf("$%d.%02d", cents/100, cents%100)
}
