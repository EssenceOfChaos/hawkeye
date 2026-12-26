package imports_test

import (
	"fmt"
	"testing"

	"hawkeye/internal/imports"
	"hawkeye/internal/plans"
)

// fitPlan is Pro's limits as far as fitting reads them.
var fitPlan = plans.Plan{Code: "pro", MaxMonitors: 50, MaxStatusPages: 3, MaxStatusPageDomains: 1}

func monitorItems(n int, outcome string) []imports.Item {
	out := make([]imports.Item, 0, n)
	for i := range n {
		out = append(out, imports.Item{Ref: fmt.Sprintf("x:monitor:%s%d", outcome, i), Kind: imports.KindMonitor, Outcome: outcome})
	}
	return out
}

func TestFits(t *testing.T) {
	ask := func(r imports.Reason) imports.Preview {
		p := imports.Preview{Items: monitorItems(1, imports.OutcomeAsIs)}
		p.Ask(r, p.Items[0].Ref, "?", "Move")
		return p
	}
	change := func(kind, ref string, r imports.Reason) imports.Preview {
		return imports.Preview{Items: []imports.Item{{Ref: ref, Kind: kind, Outcome: imports.OutcomeCantMove, Changes: []imports.Change{{Reason: r}}}}}
	}
	for _, c := range []struct {
		name    string
		p       imports.Preview
		domains int
		paused  map[string]bool
		n       int
		ok      bool
	}{
		{name: "50 monitors", p: imports.Preview{Items: monitorItems(50, imports.OutcomeChanged)}, n: 50, ok: true},
		{name: "51 monitors", p: imports.Preview{Items: monitorItems(51, imports.OutcomeAsIs)}, n: 51},
		{name: "can't-move items aren't counted", p: imports.Preview{Items: append(monitorItems(50, imports.OutcomeAsIs),
			monitorItems(5, imports.OutcomeCantMove)...)}, n: 50, ok: true},
		{name: "faster than the plan", p: ask(imports.ReasonIntervalBelowPlan)},
		{name: "a write that may be repeated that often", p: ask(imports.ReasonWriteInterval), n: 1, ok: true},
		{name: "a port check", p: change(imports.KindMonitor, "x:monitor:1", imports.ReasonPortNeedsPlan)},
		{name: "a maintenance window", p: change(imports.KindMaintenance, "x:maintenance:1", imports.ReasonMaintenanceNeedsPlan)},
		{name: "a paused maintenance window", p: change(imports.KindMaintenance, "x:maintenance:1", imports.ReasonMaintenanceNeedsPlan),
			paused: map[string]bool{"x:maintenance:1": true}, ok: true},
		{name: "a status page domain", domains: 1, ok: true},
		{name: "two status page domains", domains: 2},
	} {
		if n, ok := imports.Fits(c.p, fitPlan, c.domains, c.paused); ok != c.ok || ok && n != c.n {
			t.Errorf("%s: %d monitors, fits %v; want %d, %v", c.name, n, ok, c.n, c.ok)
		}
	}
}

func TestCheapestFit(t *testing.T) {
	ps := []plans.Plan{{Code: "agency", MonthlyPriceCents: 5900}, {Code: "free"}, {Code: "pro", MonthlyPriceCents: 1900}}
	p, n, ok := imports.CheapestFit(ps, func(p plans.Plan) (int, bool) { return 7, p.Code != "free" })
	if !ok || p.Code != "pro" || n != 7 {
		t.Errorf("got %s, %d, %v; want pro", p.Code, n, ok)
	}
	if ps[0].Code != "agency" {
		t.Error("the caller's plans were reordered")
	}
	if _, _, ok := imports.CheapestFit(ps, func(plans.Plan) (int, bool) { return 0, false }); ok {
		t.Error("nothing fits, yet a plan was returned")
	}
}

func TestDollars(t *testing.T) {
	for cents, want := range map[int]string{0: "$0", 1900: "$19", 950: "$9.50"} {
		if got := imports.Dollars(cents); got != want {
			t.Errorf("%d: %s, want %s", cents, got, want)
		}
	}
}

func TestSourceByID(t *testing.T) {
	s, ok := imports.SourceByID("uptimerobot")
	if !ok || s != (imports.SourceInfo{ID: "uptimerobot", Name: "UptimeRobot", Path: "/monitors/import/uptimerobot"}) {
		t.Errorf("uptimerobot: %+v, %v", s, ok)
	}
	if _, ok := imports.SourceByID("nagios"); ok {
		t.Error("an unknown source was found")
	}
}
