package checkly

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"hawkeye/internal/imports"
	"hawkeye/internal/plans"
)

// savings compares Checkly's list price for the account's plan, add-ons and active checks with the cheapest HawkEye plan that holds
// everything the import would create (docs/plan-checkly-import.md, "The savings figure"). It returns nil, so nothing is shown, unless HawkEye
// is cheaper, everything was read and every price is known.
func (t Target) savings(a *Account) *imports.Savings {
	if len(t.Plans) == 0 || t.Now.IsZero() || len(a.Refused) > 0 || len(a.Unreadable) > 0 {
		return nil
	}
	checked, err := time.Parse(time.DateOnly, Prices.CheckedOn)
	if err != nil || t.Now.Sub(checked) > imports.MaxPriceAge {
		return nil
	}
	if usesSMSOrPhone(a) { // HawkEye doesn't offer those alerts, so the prices don't compare like for like
		return nil
	}
	p, n, ok := imports.CheapestFit(t.Plans, func(p plans.Plan) (int, bool) { return t.fits(a, p) })
	if !ok || n == 0 {
		return nil
	}
	cents, ok := listPrice(t.movedPart(a, p))
	if !ok || p.MonthlyPriceCents >= cents {
		return nil
	}
	theirs, _ := planPrice(a.Plan)
	s := describe(theirs, cents, p, n, checked)
	if t.asksAboutWrites(a, p) {
		s.Footnote += " This assumes your checks that change data keep running as often as they do now."
	}
	return s
}

// asksAboutWrites reports whether moving to plan p asks if requests that change data are safe to repeat as often as now. The comparison
// counts them at that speed, which isn't the answer picked in advance, so it has to say so.
func (t Target) asksAboutWrites(a *Account, p plans.Plan) bool {
	prev, _ := mapAccount(a, Target{Plan: p, Regions: t.Regions, Now: t.Now})
	return slices.ContainsFunc(prev.Questions, func(q imports.Question) bool { return q.Reason == imports.ReasonWriteInterval })
}

// movedPart is the account with each check in only as many locations as HawkEye's plan p would check it from. Checkly bills a parallel check
// once per location, and the ones that don't move aren't something HawkEye does for less.
func (t Target) movedPart(a *Account, p plans.Plan) *Account {
	prev, _ := mapAccount(a, Target{Plan: p, Regions: t.Regions, Now: t.Now})
	places := map[string]int{}
	for _, it := range prev.Items {
		if it.Monitor != nil {
			places[it.Ref] = max(len(it.Monitor.Input.Regions), 1) // no regions means the primary alone
		}
	}
	out := *a
	out.Checks = slices.Clone(a.Checks)
	for i, c := range out.Checks {
		if n, ok := places[ref("monitor", c.ID)]; ok && len(c.Locations) > n {
			out.Checks[i].Locations = c.Locations[:n]
		}
	}
	return &out
}

func planPrice(name string) (PlanPrice, bool) {
	i := slices.IndexFunc(Prices.Plans, func(p PlanPrice) bool { return strings.EqualFold(p.Plan, strings.TrimSpace(name)) })
	if i < 0 {
		return PlanPrice{}, false
	}
	return Prices.Plans[i], true
}

// listPrice is what Checkly lists for the account a month, rounded down to whole dollars: its plan, its add-ons, and the uptime monitors and
// API runs its active checks use past the plan's. Not ok when any part of that has no price in Prices.
func listPrice(a *Account) (cents int, ok bool) {
	plan, ok := planPrice(a.Plan)
	if !ok || plan.UptimeMonitors == 0 || plan.APIRuns == 0 {
		return 0, false
	}
	cents = plan.MonthlyCents
	for name, tier := range a.Addons {
		i := slices.IndexFunc(Prices.Addons, func(p AddonPrice) bool { return p.Addon == name && p.Tier == tier })
		if i < 0 {
			return 0, false
		}
		cents += Prices.Addons[i].MonthlyCents
	}
	uptime, runs := 0, 0
	for _, c := range activeChecks(a) {
		switch c.Type {
		case "API":
			runs += monthlyRuns(c)
		case "URL", "HEARTBEAT", "TCP", "DNS", "SSL", "ICMP":
			uptime++
		}
	}
	cents += blocks(uptime-plan.UptimeMonitors, 25)*Prices.ExtraMonitorsPer25Cents + blocks(runs-plan.APIRuns, 10_000)*Prices.PrepaidPer10kCents
	return wholeDollars(cents), true
}

// blocks is how many blocks of size cover n, a part block counting as one.
func blocks(n, size int) int { return (max(n, 0) + size - 1) / size }

func wholeDollars(cents int) int { return cents / 100 * 100 }

// activeChecks are the checks that run: neither they nor their group is off, by the mapping's own rule.
func activeChecks(a *Account) []Check {
	m := &mapper{groups: groupsByID(a)}
	return slices.DeleteFunc(slices.Clone(a.Checks), m.paused)
}

// fits maps the account for plan p, with the mapping's own rules, and reports whether p holds all of it (imports.Fits), every active check
// moves as often as it runs now, and the status pages, which don't move, could be made again there.
func (t Target) fits(a *Account, p plans.Plan) (n int, ok bool) {
	prev, _ := mapAccount(a, Target{Plan: p, Regions: t.Regions, Now: t.Now})
	active := map[string]bool{}
	for _, c := range activeChecks(a) {
		active[ref("monitor", c.ID)] = true
	}
	for _, it := range prev.Items {
		// A change for ReasonWriteInterval is a check slowed on every plan, so not the same checks for less. Fits already refuses a plan too
		// slow for the others.
		slowed := slices.ContainsFunc(it.Changes, func(ch imports.Change) bool { return ch.Reason == imports.ReasonWriteInterval })
		if active[it.Ref] && (slowed || it.Outcome == imports.OutcomeCantMove) {
			return 0, false
		}
	}
	domains := 0
	for _, sp := range a.StatusPages {
		if strings.TrimSpace(sp.CustomDomain) != "" {
			domains++
		}
	}
	if p.MaxStatusPages >= 0 && len(a.StatusPages) > p.MaxStatusPages {
		return 0, false
	}
	return imports.Fits(prev, p, domains, nil)
}

// describe words the comparison: a headline, the explainer with both prices, and the footnote that they are list prices. Hedged ("could",
// "about") because we compare list prices, not what the person pays. A plan that fits on HawkEye Free gets no savings figure, as for
// UptimeRobot.
func describe(theirs PlanPrice, cents int, p plans.Plan, n int, checked time.Time) *imports.Savings {
	fit := "fit"
	if n == 1 {
		fit = "fits"
	}
	saved := imports.Dollars(wholeDollars(cents - p.MonthlyPriceCents))
	title := fmt.Sprintf("It looks like you could save %s a month by switching!", saved)
	text := fmt.Sprintf("The listed price for Checkly %s with your checks is about %s a month. Your %s %s HawkEye %s",
		theirs.Plan, imports.Dollars(cents), plural(n, "monitor"), fit, p.Name)
	if p.MonthlyPriceCents == 0 {
		title = fmt.Sprintf("It looks like HawkEye %s could cover your monitors!", p.Name)
		text += "."
	} else {
		text += fmt.Sprintf(" at %s a month for an estimated savings of %s a month.", imports.Dollars(p.MonthlyPriceCents), saved)
	}
	people := "1 person"
	if p.MaxTeamMembers != 1 {
		people = fmt.Sprintf("%d people", p.MaxTeamMembers)
	}
	return &imports.Savings{
		TheirPlan: theirs.Plan, TheirMonitorLimit: theirs.UptimeMonitors, TheirMonthlyCents: cents,
		HawkEyePlan: p.Code, HawkEyePlanName: p.Name, HawkEyeMonthlyCents: p.MonthlyPriceCents,
		Monitors: n, PricesCheckedOn: Prices.CheckedOn, Title: title, Text: text,
		Footnote: fmt.Sprintf("Checkly's monthly list prices on %s, with extra API runs at its prepaid rate of %s per 10,000. "+
			"If you pay yearly or have a discount, you may pay less. HawkEye %s includes %s.",
			checked.Format("Jan 2, 2006"), imports.Dollars(Prices.PrepaidPer10kCents), p.Name, people),
	}
}
