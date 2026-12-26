package uptimerobot

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"hawkeye/internal/imports"
	"hawkeye/internal/plans"
)

// onSale are HawkEye's plans as the plans table has them, with prices: the comparison picks the cheapest that fits.
var onSale = []plans.Plan{
	{Code: "agency", Name: "Agency", MonthlyPriceCents: 5900, MaxMonitors: 200, MinimumCheckIntervalSeconds: 30, TCPEnabled: true,
		MaintenanceEnabled: true, MaxStatusPages: 10, MaxStatusPageDomains: 10},
	{Code: "free", Name: "Free", MaxMonitors: 5, MinimumCheckIntervalSeconds: 300, MaxStatusPages: 1},
	{Code: "pro", Name: "Pro", MonthlyPriceCents: 1900, MaxMonitors: 50, MinimumCheckIntervalSeconds: 60, TCPEnabled: true,
		MaintenanceEnabled: true, MaxStatusPages: 3},
}

// checkedOn is Prices.CheckedOn as a time; tests compare a few days after it.
func checkedOn(t *testing.T) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, Prices.CheckedOn)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// websites is n copies of the plain Step 0 website check, each checked every interval seconds.
func websites(t *testing.T, n, interval int) []Monitor {
	out := make([]Monitor, n)
	for i := range out {
		out[i] = baseMonitor(t, func(m *Monitor) { m.ID, m.Interval = int64(1000+i), interval })
	}
	return out
}

func onPlan(plan string, limit int, ms []Monitor) *Account {
	return &Account{User: User{ActiveSubscription: Subscription{Plan: plan, MonitorLimit: limit, Status: "active"}}, Monitors: ms}
}

func compare(t *testing.T, a *Account) *imports.Savings {
	t.Helper()
	p, _ := Map(a, Target{Plan: onSale[1], Plans: onSale, Now: checkedOn(t).AddDate(0, 0, 3)})
	return p.Savings
}

// footnote is what the comparison says under it, dated from Prices so that checking the prices again doesn't break the test.
func footnote(t *testing.T) string {
	return "UptimeRobot's monthly list price on " + checkedOn(t).Format("Jan 2, 2006") + ". If you pay yearly or are on an older plan, you may pay less."
}

func TestSavingsNameTheCheapestPlanThatFits(t *testing.T) {
	for name, tc := range map[string]struct {
		a           *Account
		title, text string
		plan        string
	}{
		"Solo 50 to Pro": {onPlan("Solo", 50, websites(t, 34, 60)), "It looks like you could save $9 a month by switching!",
			"The listed price for UptimeRobot Solo with 50 monitors is $28 a month. Your 34 monitors fit HawkEye Pro at $19 a month for an estimated savings of $9 a month.", "pro"},
		"Team using 40 at a minute fits Pro": {onPlan("Team", 100, websites(t, 40, 60)), "It looks like you could save $20 a month by switching!",
			"The listed price for UptimeRobot Team with 100 monitors is $39 a month. Your 40 monitors fit HawkEye Pro at $19 a month for an estimated savings of $20 a month.", "pro"},
		"the plan name in capitals": {onPlan("SOLO", 50, websites(t, 3, 60)), "It looks like you could save $9 a month by switching!",
			"The listed price for UptimeRobot Solo with 50 monitors is $28 a month. Your 3 monitors fit HawkEye Pro at $19 a month for an estimated savings of $9 a month.", "pro"},
		"fits Free: no savings figure": {onPlan("Solo", 10, websites(t, 4, 300)), "It looks like HawkEye Free could cover your monitors!",
			"The listed price for UptimeRobot Solo with 10 monitors is $13 a month. Your 4 monitors fit HawkEye Free.", "free"},
		"one monitor": {onPlan("Solo", 10, websites(t, 1, 300)), "It looks like HawkEye Free could cover your monitors!",
			"The listed price for UptimeRobot Solo with 10 monitors is $13 a month. Your 1 monitor fits HawkEye Free.", "free"},
	} {
		t.Run(name, func(t *testing.T) {
			s := compare(t, tc.a)
			if s == nil {
				t.Fatal("no comparison")
			}
			if s.Title != tc.title || s.Text != tc.text || s.HawkEyePlan != tc.plan || s.Footnote != footnote(t) || s.PricesCheckedOn != Prices.CheckedOn {
				t.Errorf("got %+v", s)
			}
		})
	}
}

func TestSavingsCountWhatTheImportCreates(t *testing.T) {
	// A paused monitor counts toward the plan's limit, so 5 websites and a paused one need Pro, not Free.
	ms := websites(t, 6, 300)
	ms[5].Status = "PAUSED"
	if s := compare(t, onPlan("Solo", 50, ms)); s == nil || s.HawkEyePlan != "pro" || s.Monitors != 6 {
		t.Errorf("paused: %+v", s)
	}
	// A monitor that can't move on any plan doesn't count.
	ms = append(websites(t, 2, 300), baseMonitor(t, func(m *Monitor) { m.ID, m.Type = 9, "UDP" }))
	if s := compare(t, onPlan("Solo", 10, ms)); s == nil || s.Monitors != 2 {
		t.Errorf("udp: %+v", s)
	}
}

func TestSavingsNeedThePlanToHoldEverything(t *testing.T) {
	small := func() *Account { return onPlan("Solo", 50, websites(t, 3, 300)) }

	port := small()
	port.Monitors = append(port.Monitors, stepZeroMonitor(t, "monitors_port.json", func(m *Monitor) { m.ID, m.Port, m.Interval = 50, ptr(22), 300 }))
	window := small()
	window.Maintenance = []MaintenanceWindow{{ID: 5, Name: "Nightly", Interval: "daily", Date: ptr("2026-12-20"), Time: "03:30:00", Duration: 30,
		AutoAddMonitors: true}}
	for name, a := range map[string]*Account{"a port check": port, "a maintenance window": window} {
		if s := compare(t, a); s == nil || s.HawkEyePlan != "pro" {
			t.Errorf("%s needs Pro: %+v", name, s)
		}
	}

	pausedWindow := small()
	pausedWindow.Maintenance = []MaintenanceWindow{{ID: 6, Name: "Paused", Interval: "daily", Date: ptr("2026-12-20"), Time: "03:00:00",
		Duration: 30, Status: "paused"}}
	if s := compare(t, pausedWindow); s == nil || s.HawkEyePlan != "free" {
		t.Errorf("a paused window moves on no plan, so it needs none: %+v", s)
	}
}

func TestNoSavingsShown(t *testing.T) {
	withDomain := onPlan("Solo", 50, websites(t, 3, 300))
	withDomain.StatusPages = []StatusPage{{ID: 1, FriendlyName: "Status", MonitorIDs: []int64{0}, CustomDomain: ptr("status.example.com")}}
	sms := onPlan("Solo", 50, websites(t, 3, 60))
	sms.Contacts = []Contact{{ID: 1, Type: "ProSms", Status: "Active", Value: "+15550100"}}
	canceled := onPlan("Solo", 50, websites(t, 3, 60))
	canceled.User.ActiveSubscription.Status = "canceled"

	for name, a := range map[string]*Account{
		"HawkEye costs more (Team at 30 seconds needs Agency)": onPlan("Team", 100, websites(t, 100, 30)),
		"HawkEye costs more (Solo 10 needs Pro)":               onPlan("Solo", 10, websites(t, 8, 60)),
		"no plan checks every 15 seconds":                      onPlan("Team", 100, websites(t, 3, 15)),
		"a custom status page domain needs Agency":             withDomain,
		"SMS alerts":                       sms,
		"a subscription that isn't active": canceled,
		"UptimeRobot Free":                 onPlan("FREE", 50, websites(t, 3, 300)),
		"a tier we have no price for":      onPlan("Solo", 25, websites(t, 3, 60)),
		"Scale":                            onPlan("Scale", 1000, websites(t, 3, 60)),
		"nothing that becomes a monitor":   onPlan("Solo", 50, nil),
	} {
		if s := compare(t, a); s != nil {
			t.Errorf("%s: %+v", name, s)
		}
	}

	// An SMS contact that was never activated never sent an alert.
	inactive := onPlan("Solo", 50, websites(t, 3, 60))
	inactive.Contacts = []Contact{{ID: 1, Type: "ProSms", Status: "NotActivated"}}
	if compare(t, inactive) == nil {
		t.Error("an SMS contact never activated hid the comparison")
	}
}

func TestSavingsStopWhenThePricesAreOld(t *testing.T) {
	a := onPlan("Solo", 50, websites(t, 3, 60))
	at := func(days int) *imports.Savings {
		p, _ := Map(a, Target{Plan: onSale[1], Plans: onSale, Now: checkedOn(t).AddDate(0, 0, days)})
		return p.Savings
	}
	if at(89) == nil {
		t.Error("hidden 89 days after the prices were checked")
	}
	if s := at(91); s != nil {
		t.Errorf("shown 91 days after the prices were checked: %+v", s)
	}
	if p, _ := Map(a, Target{Plan: onSale[1]}); p.Savings != nil {
		t.Error("compared without the plans on sale")
	}
}

// The recorded Free account's /user/me has the plan, and an activeSubscription we don't expect leaves it empty instead of failing the read.
func TestTheSubscriptionIsRead(t *testing.T) {
	var u User
	if err := json.Unmarshal([]byte(fixture(t, "user_me.json")), &u); err != nil {
		t.Fatal(err)
	}
	if u.ActiveSubscription != (Subscription{Plan: "FREE", MonitorLimit: 50}) || u.MonitorsCount != 7 {
		t.Errorf("%+v", u)
	}
	odd := strings.Replace(fixture(t, "user_me.json"), `"plan": "FREE"`, `"plan": {"name": "Solo"}`, 1)
	if odd == fixture(t, "user_me.json") {
		t.Fatal("the fixture changed; update this test")
	}
	u = User{}
	if err := json.Unmarshal([]byte(odd), &u); err != nil || u.ActiveSubscription != (Subscription{}) || u.MonitorsCount != 7 {
		t.Errorf("err %v, %+v", err, u)
	}
}

// The comparison pages state UptimeRobot's prices too, from web/src/uptimerobotPrices.json; this test fails when that file and Prices differ.
// To refresh it after changing Prices, run this test with UPDATE_PRICES_JSON=1.
const pricesJSON = "../../../web/src/uptimerobotPrices.json"

func TestWebsitePricesMatch(t *testing.T) {
	want, err := json.MarshalIndent(Prices, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	if os.Getenv("UPDATE_PRICES_JSON") == "1" {
		if err := os.WriteFile(pricesJSON, want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(pricesJSON)
	if err != nil {
		t.Fatalf("%v (create it with UPDATE_PRICES_JSON=1)", err)
	}
	var gotPrices, wantPrices any
	if err := json.Unmarshal(got, &gotPrices); err != nil {
		t.Fatalf("web/src/uptimerobotPrices.json: %v", err)
	}
	if err := json.Unmarshal(want, &wantPrices); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotPrices, wantPrices) {
		t.Fatalf("web/src/uptimerobotPrices.json no longer matches Prices; rerun with UPDATE_PRICES_JSON=1.\nwant:\n%s", want)
	}
}
