package uptimerobot

import (
	"fmt"
	"strings"
	"time"

	"hawkeye/internal/imports"
	"hawkeye/internal/plans"
)

// savings compares UptimeRobot's list price for the account's plan with the cheapest HawkEye plan that holds everything the import would
// create, with the settings the account has now (docs/plan-uptimerobot-savings.md). It returns nil, so nothing is shown, unless HawkEye is
// cheaper and the plan's price is known.
func (t Target) savings(a *Account) *imports.Savings {
	if len(t.Plans) == 0 || t.Now.IsZero() {
		return nil
	}
	price, ok := priceFor(a.User.ActiveSubscription)
	if !ok {
		return nil
	}
	checked, err := time.Parse(time.DateOnly, Prices.CheckedOn)
	if err != nil || t.Now.Sub(checked) > imports.MaxPriceAge {
		return nil
	}
	if s := strings.TrimSpace(a.User.ActiveSubscription.Status); s != "" && !strings.EqualFold(s, "active") {
		return nil
	}
	if usesSMSOrVoice(a) {
		// They pay for alerts HawkEye doesn't offer, so the prices don't compare like for like.
		return nil
	}
	p, n, ok := imports.CheapestFit(t.Plans, func(p plans.Plan) (int, bool) { return fits(a, p) })
	if !ok || n == 0 || p.MonthlyPriceCents >= price.MonthlyCents {
		return nil
	}
	return describe(price, p, n, checked)
}

// priceFor finds the plan's price by its name and monitor limit together; a pair not in Prices (a renamed or older plan, Scale) has none.
func priceFor(s Subscription) (Price, bool) {
	name := strings.TrimSpace(s.Plan)
	for _, p := range Prices.Plans {
		if strings.EqualFold(p.Plan, name) && p.Monitors == s.MonitorLimit {
			return p, true
		}
	}
	return Price{}, false
}

func usesSMSOrVoice(a *Account) bool {
	for _, c := range a.Contacts {
		t := strings.ToLower(c.Type)
		if c.Status != "NotActivated" && (strings.Contains(t, "sms") || strings.Contains(t, "voice")) {
			return true
		}
	}
	return false
}

// fits maps the account for plan p, with the mapping's own rules, and reports whether p holds all of it (imports.Fits).
func fits(a *Account, p plans.Plan) (n int, ok bool) {
	prev, _ := mapAccount(a, Target{Plan: p})
	paused := map[string]bool{}
	for _, w := range a.Maintenance {
		paused[ref("maintenance", w.ID)] = strings.EqualFold(w.Status, "paused")
	}
	domains := 0
	for _, sp := range a.StatusPages {
		if sp.CustomDomain != nil && strings.TrimSpace(*sp.CustomDomain) != "" {
			domains++
		}
	}
	return imports.Fits(prev, p, domains, paused)
}

// describe words the comparison: a headline, the explainer with both prices, and the footnote that they are list prices. Hedged ("could",
// "estimated") because we compare list prices, not what the person pays. A plan that fits on HawkEye Free gets no savings figure: "save $13"
// from a free plan reads as too good to be true.
func describe(price Price, p plans.Plan, n int, checked time.Time) *imports.Savings {
	fit := "fit"
	if n == 1 {
		fit = "fits"
	}
	saved := imports.Dollars(price.MonthlyCents - p.MonthlyPriceCents)
	title := fmt.Sprintf("It looks like you could save %s a month by switching!", saved)
	text := fmt.Sprintf("The listed price for UptimeRobot %s with %d monitors is %s a month. Your %s %s HawkEye %s",
		price.Plan, price.Monitors, imports.Dollars(price.MonthlyCents), plural(n, "monitor"), fit, p.Name)
	if p.MonthlyPriceCents == 0 {
		title = fmt.Sprintf("It looks like HawkEye %s could cover your monitors!", p.Name)
		text += "."
	} else {
		text += fmt.Sprintf(" at %s a month for an estimated savings of %s a month.", imports.Dollars(p.MonthlyPriceCents), saved)
	}
	return &imports.Savings{
		TheirPlan: price.Plan, TheirMonitorLimit: price.Monitors, TheirMonthlyCents: price.MonthlyCents,
		HawkEyePlan: p.Code, HawkEyePlanName: p.Name, HawkEyeMonthlyCents: p.MonthlyPriceCents,
		Monitors: n, PricesCheckedOn: Prices.CheckedOn, Title: title, Text: text,
		Footnote: fmt.Sprintf("UptimeRobot's monthly list price on %s. If you pay yearly or are on an older plan, you may pay less.",
			checked.Format("Jan 2, 2006")),
	}
}
