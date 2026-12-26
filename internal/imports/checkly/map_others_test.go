package checkly

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"hawkeye/internal/imports"
	"hawkeye/internal/maintenance"
	"hawkeye/internal/notifications"
	"hawkeye/internal/plans"
)

var mapNow = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

func mapOthers(t *testing.T, a *Account) (map[string]imports.Item, imports.Preview, imports.Secrets) {
	t.Helper()
	p, s := Map(a, Target{Plan: withWindows(), Regions: serverRegions, Now: mapNow})
	items := map[string]imports.Item{}
	for _, it := range p.Items {
		if _, twice := items[it.Ref]; twice {
			t.Errorf("two items have the ref %s", it.Ref)
		}
		items[it.Ref] = it
	}
	return items, p, s
}

func TestMapChannels(t *testing.T) {
	const slack, hook = "https://hooks.slack.com/services/T0/B0/sentinel", "https://ops.example.com/sentinel?k=1"
	items, p, s := mapOthers(t, &Account{Channels: []Channel{
		{ID: 1, Type: "EMAIL", Config: ChannelConfig{Address: "a@example.com, b@example.com"}},
		{ID: 2, Type: "SLACK", Config: ChannelConfig{URL: slack, Channel: "#ops"}},
		{ID: 3, Type: "WEBHOOK", Config: ChannelConfig{URL: hook, Name: "Pager"}},
		{ID: 4, Type: "WEBHOOK", Config: ChannelConfig{URL: "https://discord.com/api/webhooks/123456789012345678/sentinel", Name: "Discord"}},
		{ID: 5, Type: "SMS", Config: ChannelConfig{Name: "On call"}},
		{ID: 6, Type: "CALL"},
		{ID: 7, Type: "PAGERDUTY", Config: ChannelConfig{ServiceKey: "sentinel", ServiceName: "Shop"}},
		{ID: 8, Type: "OPSGENIE"},
		{ID: 9, Type: "SLACK_APP"},
		{ID: 10, Type: "CARRIER_PIGEON"},
		{ID: 11, Type: "WEBHOOK", Config: ChannelConfig{URL: "https://example.com/{{sentinel}}"}},
		{ID: 12, Type: "WEBHOOK", Config: ChannelConfig{URL: "http://10.0.0.1/sentinel"}},
		{ID: 13, Type: "EMAIL", SendFailure: ptr(false), SendRecovery: ptr(false), Config: ChannelConfig{Address: "quiet@example.com"}},
		{ID: 14, Type: "EMAIL", SendFailure: ptr(true), SendRecovery: ptr(false), Config: ChannelConfig{Address: "down@example.com"}},
	}})
	for ref, want := range map[string]string{"ck:channel:1": "a@example.com", "ck:channel:1:2": "b@example.com"} {
		if d := items[ref].Destination; d == nil || d.Channel != notifications.ChannelEmail || d.Email != want || items[ref].Outcome != imports.OutcomeAsIs {
			t.Errorf("%s: %+v", ref, items[ref])
		}
	}
	for ref, want := range map[string]struct{ channel, label, secret string }{
		"ck:channel:2": {notifications.ChannelSlack, "#ops", slack},
		"ck:channel:3": {notifications.ChannelWebhook, "Pager", hook},
		"ck:channel:4": {notifications.ChannelDiscord, "Discord", "https://discord.com/api/webhooks/123456789012345678/sentinel"},
	} {
		if d := items[ref].Destination; d == nil || d.Channel != want.channel || d.Label != want.label || !d.HasSecret || s[ref] != want.secret {
			t.Errorf("%s: %+v, secret moved %v", ref, d, s[ref] == want.secret)
		}
	}
	if got := reasons(items["ck:channel:3"]); !slices.Equal(got, []imports.Reason{imports.ReasonWebhookPayload}) {
		t.Errorf("webhook reasons %v", got)
	}
	for ref, want := range map[string]imports.Reason{"ck:channel:5": imports.ReasonContactSMSPhone, "ck:channel:6": imports.ReasonContactSMSPhone,
		"ck:channel:7": imports.ReasonContactIntegration, "ck:channel:8": imports.ReasonContactIntegration, "ck:channel:9": imports.ReasonContactIntegration,
		"ck:channel:10": imports.ReasonContactIntegration, "ck:channel:11": "", "ck:channel:12": "", "ck:channel:13": ""} {
		if it := items[ref]; it.Outcome != imports.OutcomeCantMove || it.Changes[0].Reason != want || it.Changes[0].Text == "" {
			t.Errorf("%s: %+v, want can't move for %q", ref, it, want)
		}
	}
	if it := items["ck:channel:14"]; it.Outcome != imports.OutcomeChanged || !changed(it, "when it recovers") {
		t.Errorf("failure alerts only: %+v", it)
	}
	if b, _ := json.Marshal(p); strings.Contains(string(b), "sentinel") {
		t.Error("the preview holds a channel's address")
	}
}

func TestChannelsStayWithTheirChecks(t *testing.T) {
	check := func(id string, group *int64) Check {
		return plain(func(c *Check) { c.ID, c.Name, c.GroupID = id, id, group })
	}
	items, _, _ := mapOthers(t, &Account{
		Checks: []Check{check("a", nil), check("b", ptr(int64(7))), check("c", nil)},
		Groups: []Group{{ID: 7, Name: "Group", Activated: true}},
		Channels: []Channel{
			{ID: 1, Type: "EMAIL", Config: ChannelConfig{Address: "a@example.com"}, Subscriptions: []Subscription{
				{CheckID: ptr("a"), Activated: true}, {CheckID: ptr("b"), Activated: true}, {CheckID: ptr("c"), Activated: false}, {GroupID: ptr(int64(7)), Activated: true}}},
			{ID: 2, Type: "EMAIL", Config: ChannelConfig{Address: "g@example.com"}, Subscriptions: []Subscription{{GroupID: ptr(int64(7)), Activated: true}}},
			{ID: 3, Type: "SMS", Subscriptions: []Subscription{{CheckID: ptr("c"), Activated: true}}},
		}})
	for id, want := range map[string][]string{"a": {"ck:channel:1"}, "b": {"ck:channel:1", "ck:channel:2"}, "c": {}} {
		if got := items["ck:monitor:"+id].Monitor.Destinations; !slices.Equal(got, want) || got == nil {
			t.Errorf("%s alerts %v, want %v", id, got, want)
		}
	}
}

func TestUsesSMSOrPhone(t *testing.T) {
	on, off := plain(nil), plain(func(c *Check) { c.ID, c.Activated = "off", false })
	groups := []Group{{ID: 1, Activated: true}, {ID: 2}}
	for name, c := range map[string]struct {
		channel Channel
		want    bool
	}{
		"on an active check":       {Channel{Type: "SMS", Subscriptions: []Subscription{{CheckID: ptr("c1"), Activated: true}}}, true},
		"on an active group":       {Channel{Type: "CALL", Subscriptions: []Subscription{{GroupID: ptr(int64(1)), Activated: true}}}, true},
		"on a check that is off":   {Channel{Type: "SMS", Subscriptions: []Subscription{{CheckID: ptr("off"), Activated: true}}}, false},
		"on a group that is off":   {Channel{Type: "SMS", Subscriptions: []Subscription{{GroupID: ptr(int64(2)), Activated: true}}}, false},
		"with subscription off":    {Channel{Type: "SMS", Subscriptions: []Subscription{{CheckID: ptr("c1")}}}, false},
		"on nothing":               {Channel{Type: "SMS"}, false},
		"email on an active check": {Channel{Type: "EMAIL", Subscriptions: []Subscription{{CheckID: ptr("c1"), Activated: true}}}, false},
	} {
		if got := usesSMSOrPhone(&Account{Checks: []Check{on, off}, Groups: groups, Channels: []Channel{c.channel}}); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestMapMaintenance(t *testing.T) {
	checks := []Check{
		plain(func(c *Check) { c.ID, c.Tags = "a", []string{"shop"} }),
		plain(func(c *Check) { c.ID, c.Tags = "b", []string{"blog"} }),
		plain(func(c *Check) { c.ID, c.Type, c.Tags = "script", "BROWSER", []string{"shop", "only-script"} }),
	}
	window := func(change func(w *MaintenanceWindow)) MaintenanceWindow {
		w := MaintenanceWindow{ID: 1, Name: "Deploys", Tags: []string{"shop"}, StartsAt: "2027-01-04T02:00:00.000Z", EndsAt: "2027-01-04T03:30:00.000Z", Timezone: "UTC"}
		if change != nil {
			change(&w)
		}
		return w
	}
	every := func(n int, unit string) func(w *MaintenanceWindow) {
		return func(w *MaintenanceWindow) { w.RepeatInterval, w.RepeatUnit = n, unit }
	}
	cron := func(expr string) func(w *MaintenanceWindow) {
		return func(w *MaintenanceWindow) { w.RepeatCron = expr }
	}
	const cant, once, daily, weekly = "", maintenance.RepeatNone, maintenance.RepeatDaily, maintenance.RepeatWeekly
	for name, c := range map[string]struct {
		change func(w *MaintenanceWindow)
		repeat string // "" when it can't move
		says   string // part of a change
		ask    bool
	}{
		"once":                 {nil, once, "", false},
		"daily":                {every(1, "DAY"), daily, "", false},
		"every 7 days":         {every(7, "DAY"), weekly, "", false},
		"weekly":               {every(1, "WEEK"), weekly, "", false},
		"monthly":              {every(1, "MONTH"), weekly, "", true},
		"every other week":     {every(2, "WEEK"), cant, "every day or every week", false},
		"cron, daily":          {cron("0 2 * * *"), daily, "", false},
		"cron, one weekday":    {cron("0 2 * * 1"), weekly, "", false},
		"cron, weekdays":       {cron("0 2 * * 1-5"), cant, "every day or every week", false},
		"cron, day of a month": {cron("0 2 1 * *"), cant, "every day or every week", false},
		"over":                 {func(w *MaintenanceWindow) { w.StartsAt, w.EndsAt = "2026-01-04T02:00:00Z", "2026-01-04T03:00:00Z" }, cant, "over", false},
		"stopped repeating": {func(w *MaintenanceWindow) {
			every(1, "WEEK")(w)
			w.StartsAt, w.EndsAt, w.RepeatEndsAt = "2026-01-04T02:00:00Z", "2026-01-04T03:00:00Z", "2026-02-04T02:00:00Z"
		}, cant, "over", false},
		"started, still repeating": {func(w *MaintenanceWindow) {
			every(1, "WEEK")(w)
			w.StartsAt, w.EndsAt, w.RepeatEndsAt = "2026-01-04T02:00:00Z", "2026-01-04T03:30:00Z", "2027-02-04T02:00:00Z"
		}, weekly, "February 4, 2027", false},
		"clocks change":  {func(w *MaintenanceWindow) { every(1, "DAY")(w); w.Timezone = "Europe/Amsterdam" }, daily, "clocks change", false},
		"clocks don't":   {func(w *MaintenanceWindow) { every(1, "DAY")(w); w.Timezone = "Asia/Tokyo" }, daily, "", false},
		"all day, daily": {func(w *MaintenanceWindow) { every(1, "DAY")(w); w.EndsAt = "2027-01-05T02:00:00Z" }, cant, "never alert", false},
		"too long":       {func(w *MaintenanceWindow) { w.EndsAt = "2027-02-04T02:00:00Z" }, cant, "7 days", false},
		"unreadable":     {func(w *MaintenanceWindow) { w.StartsAt = "soon" }, cant, "can't be read", false},
		"only scripts":   {func(w *MaintenanceWindow) { w.Tags = []string{"only-script"} }, cant, "None of the checks", false},
	} {
		t.Run(name, func(t *testing.T) {
			items, p, _ := mapOthers(t, &Account{Checks: checks, Maintenance: []MaintenanceWindow{window(c.change)}})
			it := items["ck:maintenance:1"]
			if c.says != "" && !changed(it, c.says) || c.says == "" && len(it.Changes) != 0 {
				t.Errorf("changes %+v, want one saying %q", it.Changes, c.says)
			}
			if c.repeat == "" {
				if it.Outcome != imports.OutcomeCantMove {
					t.Errorf("outcome %s, want can't move", it.Outcome)
				}
				return
			}
			if it.Maintenance == nil {
				t.Fatalf("no draft: %+v", it)
			}
			in := it.Maintenance.Input
			if in.Repeat != c.repeat || in.DurationMinutes != 90 || in.AllMonitors || !slices.Equal(it.Maintenance.Monitors, []string{"ck:monitor:a"}) {
				t.Errorf("draft %+v of %v", in, it.Maintenance.Monitors)
			}
			if got := slices.Contains(asked(p), imports.ReasonMaintenanceMonthly); got != c.ask {
				t.Errorf("asked %v, want %v", got, c.ask)
			}
		})
	}

	for name, change := range map[string]func(w *MaintenanceWindow){
		"pauses every check": func(w *MaintenanceWindow) { w.Tags, w.PauseAllChecks = nil, true },
		"silences all":       func(w *MaintenanceWindow) { w.Tags, w.SilenceAllAlerts = nil, true },
	} {
		items, _, _ := mapOthers(t, &Account{Checks: checks, Maintenance: []MaintenanceWindow{window(change)}})
		if d := items["ck:maintenance:1"].Maintenance; d == nil || !d.Input.AllMonitors {
			t.Errorf("%s: %+v", name, d)
		}
	}
	items, _, _ := mapOthers(t, &Account{Checks: checks, Maintenance: []MaintenanceWindow{window(func(w *MaintenanceWindow) { w.Tags, w.SilenceAlertsTags = nil, []string{"blog"} })}})
	if d := items["ck:maintenance:1"].Maintenance; d == nil || !slices.Equal(d.Monitors, []string{"ck:monitor:b"}) {
		t.Errorf("silenced tags: %+v", d)
	}
	p, _ := Map(&Account{Maintenance: []MaintenanceWindow{window(nil)}}, Target{Plan: freePlan, Now: mapNow})
	if got := reasons(p.Items[0]); !slices.Equal(got, []imports.Reason{imports.ReasonMaintenanceNeedsPlan}) {
		t.Errorf("on Free: %v", got)
	}
}

func TestStatusPagesCantMove(t *testing.T) {
	items, _, _ := mapOthers(t, &Account{StatusPages: []StatusPage{{ID: "p1", Name: "Acme status"}}})
	it := items["ck:status_page:p1"]
	if it.Kind != imports.KindStatusPage || it.Name != "Acme status" || it.Outcome != imports.OutcomeCantMove ||
		!slices.Equal(reasons(it), []imports.Reason{imports.ReasonStatusPageServices}) {
		t.Errorf("%+v", it)
	}
}

func TestRefusedListsAreNoted(t *testing.T) {
	_, p, _ := mapOthers(t, &Account{Refused: []string{ListPlan, ListChannels, ListVariables, ListGroups}})
	var got []string
	for _, n := range p.Notes {
		got = append(got, n.Text)
	}
	want := []string{"This key couldn't read your alert channels, so add them in HawkEye by hand.",
		"This key couldn't read your variables, so checks that use one can't move.", "This key couldn't read your check groups, so checks in a group start paused."}
	if !slices.Equal(got, want) {
		t.Errorf("notes %q", got)
	}
}

func withWindows() plans.Plan {
	p := proPlan
	p.MaintenanceEnabled = true
	return p
}
