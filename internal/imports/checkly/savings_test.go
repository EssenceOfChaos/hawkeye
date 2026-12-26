package checkly

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"hawkeye/internal/imports"
	"hawkeye/internal/plans"
)

// onSale are HawkEye's plans as the plans table has them, with prices: the comparison picks the cheapest that fits.
var onSale = []plans.Plan{
	{Code: "agency", Name: "Agency", MonthlyPriceCents: 5900, MaxMonitors: 200, MinimumCheckIntervalSeconds: 30, MaxTeamMembers: 5, TCPEnabled: true,
		MaintenanceEnabled: true, MaxStatusPages: 50, MaxStatusPageDomains: 50, MaxRegions: 5},
	{Code: "free", Name: "Free", MaxMonitors: 5, MinimumCheckIntervalSeconds: 300, MaxTeamMembers: 1, MaxStatusPages: 1, MaxRegions: 1},
	{Code: "pro", Name: "Pro", MonthlyPriceCents: 1900, MaxMonitors: 50, MinimumCheckIntervalSeconds: 60, MaxTeamMembers: 3, TCPEnabled: true,
		MaintenanceEnabled: true, MaxStatusPages: 3, MaxRegions: 3},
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

// copies is n active checks of one type every minute from one location.
func copies(n int, kind string, change func(c *Check)) []Check {
	out := make([]Check, n)
	for i := range out {
		out[i] = plain(func(c *Check) {
			c.ID, c.Type, c.Frequency = fmt.Sprint(kind, i), kind, ptr(1)
			if change != nil {
				change(c)
			}
		})
	}
	return out
}

func starter(cs ...Check) *Account { return &Account{Plan: "starter", Checks: cs} }

func compareAt(t *testing.T, a *Account, days int) *imports.Savings {
	t.Helper()
	p, _ := Map(a, Target{Plan: onSale[1], Plans: onSale, Regions: serverRegions, Now: checkedOn(t).AddDate(0, 0, days)})
	return p.Savings
}

func compare(t *testing.T, a *Account) *imports.Savings {
	t.Helper()
	return compareAt(t, a, 3)
}

func off(c *Check) { c.Activated = false }

func TestListPrice(t *testing.T) {
	addons := func(communicate, resolve string) *Account {
		a := starter(copies(30, "URL", nil)...)
		a.Addons = map[string]string{"communicate": communicate, "resolve": resolve}
		return a
	}
	twoPlaces := func(c *Check) { c.Locations, c.RunParallel = []string{"us-east-1", "eu-west-1"}, true }
	var mixed []Check
	for _, kind := range []string{"URL", "HEARTBEAT", "TCP", "DNS", "SSL", "ICMP"} {
		mixed = append(mixed, copies(9, kind, twoPlaces)...)
	}
	inGroup := func(id int64) func(c *Check) { return func(c *Check) { c.GroupID = &id } }
	grouped := starter(append(copies(10, "API", inGroup(1)), copies(51, "URL", inGroup(2))...)...)
	grouped.Groups = []Group{{ID: 1}} // 1 is off, 2 couldn't be read

	for name, tc := range map[string]struct {
		a    *Account
		want int
	}{
		"30 uptime monitors":                   {starter(copies(30, "URL", nil)...), 2900},
		"50 uptime monitors":                   {starter(copies(50, "URL", nil)...), 2900},
		"51 uptime monitors":                   {starter(copies(51, "URL", nil)...), 3900},
		"76 uptime monitors":                   {starter(copies(76, "URL", nil)...), 4900},
		"54 of every uptime kind, in parallel": {starter(mixed...), 3900},
		"both add-ons":                         {addons("starter", "starter"), 6000},
		"both add-ons, team tier":              {addons("team", "team"), 11200},
		"both add-ons, free tier":              {addons("hobby", "hobby"), 2900},
		"10 API checks a minute":               {starter(copies(10, "API", nil)...), 11100},
		"the same from two at once":            {starter(copies(10, "API", twoPlaces)...), 19700},
		"the same, off":                        {starter(copies(10, "API", off)...), 2900},
		"muted checks still run":               {starter(copies(10, "API", func(c *Check) { c.Muted = true })...), 11100},
		"a group that is off, and one unread":  {grouped, 2900},
		"the plan in capitals":                 {&Account{Plan: "STARTER"}, 2900},
	} {
		if got, ok := listPrice(tc.a); !ok || got != tc.want {
			t.Errorf("%s: %d %v, want %d", name, got, ok, tc.want)
		}
	}
}

func TestTeamPrice(t *testing.T) {
	for name, tc := range map[string]struct {
		checks []Check
		want   int
	}{
		"75 uptime monitors":     {copies(75, "URL", nil), 8000},
		"76 uptime monitors":     {copies(76, "URL", nil), 9000},
		"10 API checks a minute": {copies(10, "API", nil), 14800}, // 332,000 past the plan's 100,000: 34 blocks
	} {
		if got, ok := listPrice(&Account{Plan: "team", Checks: tc.checks}); !ok || got != tc.want {
			t.Errorf("%s: %d %v, want %d", name, got, ok, tc.want)
		}
	}
}

// Checkly bills a parallel check once per location. Locations HawkEye wouldn't check from aren't part of what it does for less.
func TestOnlyLocationsHawkEyeChecksFromArePriced(t *testing.T) {
	from := func(codes ...string) func(c *Check) {
		return func(c *Check) { c.Locations, c.RunParallel = codes, true }
	}
	for name, tc := range map[string]struct {
		change func(c *Check)
		want   int
	}{
		"both near HawkEye's":   {from("us-east-1", "eu-west-1"), 19700},
		"one with none near":    {from("us-east-1", "ap-southeast-1"), 11100},
		"two near the same one": {from("us-east-1", "us-east-2"), 11100},
		"none near any":         {from("ap-southeast-1", "ap-southeast-2"), 11100},
	} {
		if s := compare(t, starter(copies(10, "API", tc.change)...)); s == nil || s.TheirMonthlyCents != tc.want {
			t.Errorf("%s: %+v, want %d", name, s, tc.want)
		}
	}
}

func TestListPriceRoundsDown(t *testing.T) {
	was := Prices
	t.Cleanup(func() { Prices = was })
	Prices.PrepaidPer10kCents = 199 // 41 blocks: 2900 + 8159
	if got, ok := listPrice(starter(copies(10, "API", nil)...)); !ok || got != 11000 {
		t.Errorf("%d %v, want 11000", got, ok)
	}
}

func TestAPlanWhoseAllowancesWereNotReadHasNoPrice(t *testing.T) {
	was := Prices
	t.Cleanup(func() { Prices = was })
	for name, change := range map[string]func(p *PlanPrice){
		"monitors": func(p *PlanPrice) { p.UptimeMonitors = 0 },
		"API runs": func(p *PlanPrice) { p.APIRuns = 0 },
	} {
		Prices.Plans = slices.Clone(was.Plans)
		change(&Prices.Plans[0])
		if got, ok := listPrice(starter()); ok {
			t.Errorf("%s: priced at %d", name, got)
		}
	}
}

func TestSavingsWords(t *testing.T) {
	date := checkedOn(t).Format("Jan 2, 2006")
	note := "Checkly's monthly list prices on " + date + ", with extra API runs at its prepaid rate of $2 per 10,000. " +
		"If you pay yearly or have a discount, you may pay less. "
	for name, tc := range map[string]struct {
		a    *Account
		want imports.Savings
	}{
		"Pro": {starter(copies(10, "API", nil)...), imports.Savings{TheirMonthlyCents: 11100, HawkEyePlan: "pro", HawkEyePlanName: "Pro",
			HawkEyeMonthlyCents: 1900, Monitors: 10, Title: "It looks like you could save $92 a month by switching!",
			Text: "The listed price for Checkly Starter with your checks is about $111 a month. Your 10 monitors fit HawkEye Pro at $19 a month " +
				"for an estimated savings of $92 a month.",
			Footnote: note + "HawkEye Pro includes 3 people."}},
		"Free: no figure": {starter(plain(nil)), imports.Savings{TheirMonthlyCents: 2900, HawkEyePlan: "free", HawkEyePlanName: "Free", Monitors: 1,
			Title:    "It looks like HawkEye Free could cover your monitors!",
			Text:     "The listed price for Checkly Starter with your checks is about $29 a month. Your 1 monitor fits HawkEye Free.",
			Footnote: note + "HawkEye Free includes 1 person."}},
	} {
		tc.want.TheirPlan, tc.want.TheirMonitorLimit, tc.want.PricesCheckedOn = "Starter", 50, Prices.CheckedOn
		if got := compare(t, tc.a); got == nil || *got != tc.want {
			t.Errorf("%s:\n got %+v\nwant %+v", name, got, tc.want)
		}
	}
}

func TestNoSavings(t *testing.T) {
	// base saves $92; each case changes one thing.
	base := func(change func(a *Account)) *Account {
		a := starter(copies(10, "API", nil)...)
		change(a)
		return a
	}
	if compare(t, base(func(*Account) {})) == nil {
		t.Fatal("the unchanged account shows no savings, so this test proves nothing")
	}
	add := func(c Check) func(a *Account) {
		return func(a *Account) { c.ID = "extra"; a.Checks = append(a.Checks, c) }
	}
	cases := map[string]*Account{
		"Hobby":              base(func(a *Account) { a.Plan = "hobby" }),
		"an unknown plan":    base(func(a *Account) { a.Plan = "enterprise" }),
		"a plan not read":    base(func(a *Account) { a.Plan = "" }),
		"an unknown tier":    base(func(a *Account) { a.Addons = map[string]string{"communicate": "enterprise"} }),
		"an empty tier":      base(func(a *Account) { a.Addons = map[string]string{"resolve": ""} }),
		"an unknown add-on":  base(func(a *Account) { a.Addons = map[string]string{"observe": "hobby"} }),
		"an active browser":  base(add(recorded(t, "browser", nil))),
		"an active script":   base(add(recorded(t, "api setup", nil))),
		"a private location": base(add(plain(func(c *Check) { c.PrivateLocations = []string{"p"} }))),
		"a check every 10 seconds": base(add(plain(func(c *Check) {
			c.Frequency, c.FrequencyOffset = ptr(0), 10
		}))),
		"a POST every 30 seconds": base(add(plain(func(c *Check) { // HawkEye sends one every minute at most, on any plan
			c.Frequency, c.FrequencyOffset, c.Request = ptr(0), 30, &Request{Method: "POST", URL: "https://example.com/orders"}
		}))),
		"SMS in use": base(func(a *Account) {
			a.Channels = []Channel{{Type: "SMS", Subscriptions: []Subscription{{CheckID: ptr("API0"), Activated: true}}}}
		}),
		"something unreadable":             base(func(a *Account) { a.Unreadable = []string{"a check"} }),
		"more pages than any plan":         base(func(a *Account) { a.StatusPages = make([]StatusPage, 51) }),
		"HawkEye costs more":               starter(copies(3, "URL", func(c *Check) { c.Frequency, c.FrequencyOffset = ptr(0), 30 })...),
		"a page's own domain needs Agency": {Plan: "starter", Checks: copies(3, "URL", nil), StatusPages: []StatusPage{{CustomDomain: "status.example.com"}}},
		"four status pages need Agency":    {Plan: "starter", Checks: copies(3, "URL", nil), StatusPages: make([]StatusPage, 4)},
		"nothing that becomes a monitor":   starter(),
	}
	for _, list := range []string{ListPlan, ListGroups, ListVariables, ListChannels, ListMaintenance, ListStatusPages} {
		cases["refused: "+list] = base(func(a *Account) { a.Refused = []string{list} })
	}
	for name, a := range cases {
		if s := compare(t, a); s != nil {
			t.Errorf("%s: %+v", name, s)
		}
	}

	a := base(func(*Account) {})
	if compareAt(t, a, 89) == nil || compareAt(t, a, 91) != nil {
		t.Error("the comparison should stop 90 days after the prices were checked")
	}
	if p, _ := Map(a, Target{Plan: onSale[1], Now: checkedOn(t)}); p.Savings != nil {
		t.Error("compared without the plans on sale")
	}

	// The same price isn't a saving.
	same := slices.Clone(onSale)
	same[2].MonthlyPriceCents = 2900
	if p, _ := Map(starter(copies(3, "URL", nil)...), Target{Plan: same[1], Plans: same, Now: checkedOn(t)}); p.Savings != nil {
		t.Errorf("at the same price: %+v", p.Savings)
	}
}

func TestStatusPagesMustFitThePlan(t *testing.T) {
	a := starter(copies(10, "API", nil)...)
	for _, tc := range []struct {
		pages []StatusPage
		want  string
	}{
		{make([]StatusPage, 3), "pro"},
		{make([]StatusPage, 4), "agency"},
		{[]StatusPage{{CustomDomain: "status.example.com"}}, "agency"},
	} {
		a.StatusPages = tc.pages
		if s := compare(t, a); s == nil || s.HawkEyePlan != tc.want {
			t.Errorf("%d pages: %+v, want %s", len(tc.pages), s, tc.want)
		}
	}
	unlimited := slices.Clone(onSale)
	unlimited[2].MaxStatusPages = -1
	a.StatusPages = make([]StatusPage, 60)
	if p, _ := Map(a, Target{Plan: onSale[1], Plans: unlimited, Now: checkedOn(t)}); p.Savings == nil || p.Savings.HawkEyePlan != "pro" {
		t.Errorf("no page limit: %+v", p.Savings)
	}
}

func TestAPausedBrowserCheckDoesNotHideSavings(t *testing.T) {
	browser := recorded(t, "browser", off)
	if s := compare(t, starter(append(copies(10, "API", nil), browser)...)); s == nil || s.Monitors != 10 || s.TheirMonthlyCents != 11100 {
		t.Errorf("%+v", s)
	}
	// Off through its group is off too.
	browser = recorded(t, "browser", func(c *Check) { c.GroupID = ptr(int64(1)) })
	a := starter(append(copies(10, "API", nil), browser)...)
	a.Groups = []Group{{ID: 1}}
	if compare(t, a) == nil {
		t.Error("a browser check in a group that is off hid the savings")
	}
}

func TestPausedChecksCostNothingInCheckly(t *testing.T) {
	// 6 checks, one of them on: one is priced, and all 6 count toward HawkEye's limit, so Free doesn't fit.
	cs := copies(6, "API", func(c *Check) { c.Frequency = ptr(60) })
	for i := range cs[1:] {
		cs[i+1].Activated, cs[i+1].Frequency = false, ptr(5)
	}
	if s := compare(t, starter(cs...)); s == nil || s.TheirMonthlyCents != 2900 || s.HawkEyePlan != "pro" || s.Monitors != 6 {
		t.Errorf("%+v", s)
	}
}

func TestAPortCheckNeedsAPaidPlan(t *testing.T) {
	port := recorded(t, "tcp", func(c *Check) { c.Request.Port = 22 })
	if s := compare(t, starter(port)); s == nil || s.HawkEyePlan != "pro" || s.Monitors != 1 {
		t.Errorf("%+v", s)
	}
}

func TestAWriteEveryMinuteKeepsItsSavings(t *testing.T) {
	a := starter(copies(10, "API", func(c *Check) { c.Request = &Request{Method: "POST", URL: "https://example.com/orders"} })...)
	const assumes = " This assumes your checks that change data keep running as often as they do now."
	if s := compare(t, a); s == nil || s.HawkEyePlan != "pro" || s.TheirMonthlyCents != 11100 || !strings.HasSuffix(s.Footnote, assumes) {
		t.Errorf("%+v", s)
	}
	// One is few enough for Free, which can't check it that often.
	if s := compare(t, starter(a.Checks[0])); s == nil || s.HawkEyePlan != "pro" {
		t.Errorf("one check: %+v", s)
	}
}

func TestAFastWriteThatIsOffDoesNotHideSavings(t *testing.T) {
	write := plain(func(c *Check) {
		c.ID, c.Activated, c.Frequency, c.FrequencyOffset, c.Request = "w", false, ptr(0), 30, &Request{Method: "POST", URL: "https://example.com/orders"}
	})
	if compare(t, starter(append(copies(10, "API", nil), write)...)) == nil {
		t.Error("a POST check that is off hid the savings")
	}
}

func TestACheckThatAsksCountsAsMoving(t *testing.T) {
	if s := compare(t, starter(recorded(t, "icmp", nil))); s == nil || s.Monitors != 1 {
		t.Errorf("%+v", s)
	}
}

func TestOnlyWindowsStillToComeNeedAPaidPlan(t *testing.T) {
	day := func(n int) string { return checkedOn(t).AddDate(0, 0, n).Format(time.RFC3339) }
	hour := func(n int) string { return checkedOn(t).AddDate(0, 0, n).Add(time.Hour).Format(time.RFC3339) }
	for name, tc := range map[string]struct {
		w    MaintenanceWindow
		want string
	}{
		"over":           {MaintenanceWindow{StartsAt: day(-9), EndsAt: hour(-9)}, "free"},
		"stopped repeat": {MaintenanceWindow{StartsAt: day(-9), EndsAt: hour(-9), RepeatUnit: "DAY", RepeatEndsAt: day(-1)}, "free"},
		"to come":        {MaintenanceWindow{StartsAt: day(9), EndsAt: hour(9)}, "pro"},
	} {
		a := starter(plain(nil))
		tc.w.PauseAllChecks = true
		a.Maintenance = []MaintenanceWindow{tc.w}
		if s := compare(t, a); s == nil || s.HawkEyePlan != tc.want {
			t.Errorf("%s: %+v, want %s", name, s, tc.want)
		}
	}
}

// The website states Checkly's prices too, checked against web/src/checklyPrices.json; this test fails when that file and Prices differ.
// To refresh it after changing Prices, run this test with UPDATE_PRICES_JSON=1.
const pricesJSON = "../../../web/src/checklyPrices.json"

func TestChecklyWebsitePricesMatch(t *testing.T) {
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
		t.Fatalf("web/src/checklyPrices.json: %v", err)
	}
	if err := json.Unmarshal(want, &wantPrices); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotPrices, wantPrices) {
		t.Fatalf("web/src/checklyPrices.json no longer matches Prices; rerun with UPDATE_PRICES_JSON=1.\nwant:\n%s", want)
	}
}
