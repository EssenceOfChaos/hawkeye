package uptimerobot

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"hawkeye/internal/imports"
	"hawkeye/internal/maintenance"
)

// decodeData reads a fixture's data list.
func decodeData[T any](t *testing.T, name string) []T {
	t.Helper()
	var page struct{ Data []T }
	if err := json.Unmarshal([]byte(fixture(t, name)), &page); err != nil {
		t.Fatal(err)
	}
	return page.Data
}

func item(t *testing.T, p imports.Preview, ref string) imports.Item {
	t.Helper()
	for _, it := range p.Items {
		if it.Ref == ref {
			return it
		}
	}
	t.Fatalf("no item %s in %+v", ref, p.Items)
	return imports.Item{}
}

func hasItem(p imports.Preview, ref string) bool {
	return slices.ContainsFunc(p.Items, func(it imports.Item) bool { return it.Ref == ref })
}

func TestMapContacts(t *testing.T) {
	contacts := decodeData[Contact](t, "alert_contacts.json")
	contacts = append(contacts, Contact{ID: 1004, Type: "ProSms", Status: "Active", Value: "+15555550100"},
		Contact{ID: 1005, Type: "Voice", Status: "Active", Value: "+15555550100"})
	a := &Account{Contacts: contacts, Integrations: decodeData[Integration](t, "spec/integrations.json")}
	p, secrets := Map(a, Target{Plan: proPlan})

	email := item(t, p, "ur:contact:1001")
	if email.Outcome != imports.OutcomeAsIs || email.Kind != imports.KindDestination || email.Destination.Channel != "email" ||
		email.Destination.Email != "owner@example.com" {
		t.Errorf("email: %+v %+v", email, email.Destination)
	}
	if hasItem(p, "ur:contact:1002") || hasItem(p, "ur:contact:1003") {
		t.Error("contacts not activated are skipped")
	}
	for _, r := range []string{"ur:contact:1004", "ur:contact:1005"} {
		if it := item(t, p, r); it.Outcome != imports.OutcomeCantMove || !slices.Equal(reasons(it), []imports.Reason{imports.ReasonContactSMSVoiceApp}) {
			t.Errorf("%s: %+v", r, it)
		}
	}

	chats := map[int64]string{3001: "slack", 3002: "teams", 3003: "discord", 3004: "pagerduty"}
	for id, channel := range chats {
		it := item(t, p, ref("integration", id))
		if it.Outcome != imports.OutcomeAsIs || it.Destination.Channel != channel || !it.Destination.HasSecret || secrets[it.Ref] == "" {
			t.Errorf("%d: %+v %+v", id, it, it.Destination)
		}
	}
	hook := item(t, p, "ur:integration:3005")
	if hook.Destination.Channel != "webhook" || !slices.Equal(reasons(hook), []imports.Reason{imports.ReasonWebhookPayload}) || secrets[hook.Ref] == "" {
		t.Errorf("webhook: %+v", hook)
	}
	for _, it := range p.Items {
		if it.Destination == nil {
			continue
		}
		raw, _ := json.Marshal(it)
		if strings.Contains(string(raw), "placeholder") {
			t.Errorf("a destination's target is only in the secrets: %s", raw)
		}
	}

	byType := map[string]Integration{}
	for _, in := range a.Integrations {
		byType[in.Type] = in
	}
	if it := item(t, p, ref("integration", byType["Telegram"].ID)); it.Outcome != imports.OutcomeCantMove ||
		!slices.Equal(reasons(it), []imports.Reason{imports.ReasonContactTelegram}) {
		t.Errorf("telegram: %+v", it)
	}
	mm := item(t, p, ref("integration", byType["Mattermost"].ID))
	if mm.Outcome != imports.OutcomeAsk || mm.Destination.Channel != "slack" || len(asked(p, mm.Ref)) != 1 {
		t.Errorf("mattermost: %+v", mm)
	}
	for _, typ := range []string{"Zapier", "GoogleChat", "Splunk", "PushBullet", "Pushover"} {
		it := item(t, p, ref("integration", byType[typ].ID))
		if it.Outcome != imports.OutcomeCantMove || !slices.Equal(reasons(it), []imports.Reason{imports.ReasonContactIntegration}) || it.Destination != nil {
			t.Errorf("%s: %+v", typ, it)
		}
	}
}

func TestMonitorDestinationsAndThreshold(t *testing.T) {
	mon := baseMonitor(t, func(m *Monitor) {
		m.AssignedAlertContacts = []AssignedContact{{AlertContactID: 1001}, {AlertContactID: 1002}, {AlertContactID: 3001, Threshold: 5},
			{AlertContactID: 3010, Threshold: 0, Recurrence: 30}}
	})
	a := &Account{Monitors: []Monitor{mon}, Contacts: decodeData[Contact](t, "alert_contacts.json"),
		Integrations: decodeData[Integration](t, "spec/integrations.json")}
	p, _ := Map(a, Target{Plan: proPlan})
	it := item(t, p, "ur:monitor:"+jsonInt(mon.ID))
	// 1002 isn't activated and 3010 (Splunk) can't move: only the destinations that move are linked.
	if !slices.Equal(it.Monitor.Destinations, []string{"ur:contact:1001", "ur:integration:3001"}) {
		t.Errorf("destinations: %v", it.Monitor.Destinations)
	}
	if d := it.Monitor.Input.AlertDelayMinutes; d == nil || *d != 5 {
		t.Errorf("alert delay: %v", d)
	}
	rs := reasons(it)
	if !slices.Contains(rs, imports.ReasonAlertRecurrence) || !slices.ContainsFunc(it.Changes, func(c imports.Change) bool {
		return c.Reason == "" && strings.Contains(c.Text, "5 minutes")
	}) {
		t.Errorf("changes: %+v", it.Changes)
	}
}

func TestMapMaintenance(t *testing.T) {
	mon := baseMonitor(t, nil)
	windows := decodeData[MaintenanceWindow](t, "spec/maintenance_windows.json")
	for i := range windows {
		windows[i].MonitorIDs = []int64{mon.ID, 999} // 999 isn't in the account
	}
	a := &Account{Monitors: []Monitor{mon}, Maintenance: windows}
	monRef := "ur:monitor:" + jsonInt(mon.ID)

	p, _ := Map(a, Target{Plan: proPlan})
	cases := []struct {
		ref, repeat string
		starts      time.Time
	}{
		{"ur:maintenance:4001", maintenance.RepeatNone, time.Date(2026, 12, 20, 2, 0, 0, 0, time.UTC)},
		{"ur:maintenance:4002", maintenance.RepeatDaily, time.Date(2026, 12, 20, 2, 0, 0, 0, time.UTC)},
		// Weekly on days 2 and 4 (Tuesday and Thursday): one HawkEye window per day, from the first such day on or after the date.
		{"ur:maintenance:4003:2", maintenance.RepeatWeekly, time.Date(2026, 12, 22, 2, 0, 0, 0, time.UTC)},
		{"ur:maintenance:4003:4", maintenance.RepeatWeekly, time.Date(2026, 12, 24, 2, 0, 0, 0, time.UTC)},
		// Monthly on the 10th: offered as weekly on the weekday of the next 10th (2027-01-10, a Sunday).
		{"ur:maintenance:4004", maintenance.RepeatWeekly, time.Date(2027, 1, 10, 2, 0, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		it := item(t, p, c.ref)
		d := it.Maintenance
		if d == nil || d.Input.Repeat != c.repeat || !d.Input.StartsAt.Equal(c.starts) || d.Input.DurationMinutes != 60 ||
			!slices.Equal(d.Monitors, []string{monRef}) || d.Input.AllMonitors {
			t.Errorf("%s: %+v", c.ref, d)
		}
	}
	if got := asked(p, "ur:maintenance:4004"); !slices.Equal(got, []imports.Reason{imports.ReasonMaintenanceMonthly}) {
		t.Errorf("monthly asks %v", got)
	}
	if got := asked(p, "ur:maintenance:4001"); len(got) != 0 {
		t.Errorf("a one-off window asks nothing: %v", got)
	}

	p, _ = Map(a, Target{Plan: freePlan})
	for _, it := range p.Items {
		if it.Kind != imports.KindMaintenance {
			continue
		}
		if it.Outcome != imports.OutcomeCantMove || !slices.Equal(reasons(it), []imports.Reason{imports.ReasonMaintenanceNeedsPlan}) || it.Maintenance != nil {
			t.Errorf("free: %+v", it)
		}
	}
	if len(p.Questions) != 0 {
		t.Errorf("nothing is asked about windows that can't move: %+v", p.Questions)
	}
}

func TestMaintenanceAllMonitors(t *testing.T) {
	w := MaintenanceWindow{ID: 5, Name: "All", Interval: "daily", Date: ptr("2026-12-20"), Time: "03:30:00", Duration: 30, AutoAddMonitors: true}
	p, _ := Map(&Account{Maintenance: []MaintenanceWindow{w}}, Target{Plan: proPlan})
	if d := item(t, p, "ur:maintenance:5").Maintenance; !d.Input.AllMonitors || len(d.Monitors) != 0 {
		t.Errorf("%+v", d)
	}
}

func TestMapStatusPages(t *testing.T) {
	pages := decodeData[StatusPage](t, "psps.json")
	p, _ := Map(&Account{StatusPages: pages}, Target{Plan: proPlan})
	it := item(t, p, "ur:status_page:1019")
	if it.Outcome != imports.OutcomeAsIs || it.StatusPage.Name != "Example 10" || !it.StatusPage.AllMonitors || it.Kind != imports.KindStatusPage {
		t.Errorf("fixture page: %+v %+v", it, it.StatusPage)
	}

	mon := baseMonitor(t, nil)
	page := StatusPage{ID: 7, FriendlyName: "Shop", MonitorIDs: []int64{mon.ID, 999}, CustomDomain: ptr("status.example.com"),
		IsPasswordSet: true, Logo: ptr("https://example.com/logo.png"), Subscription: true}
	want := []imports.Reason{imports.ReasonStatusPagePassword, imports.ReasonStatusPageSubs, imports.ReasonStatusPageLogo}

	p, _ = Map(&Account{Monitors: []Monitor{mon}, StatusPages: []StatusPage{page}}, Target{Plan: agencyPlan})
	it = item(t, p, "ur:status_page:7")
	if it.Outcome != imports.OutcomeChanged || !slices.Equal(reasons(it), want) || it.StatusPage.CustomDomain != "status.example.com" ||
		it.StatusPage.AllMonitors || !slices.Equal(it.StatusPage.Monitors, []string{"ur:monitor:" + jsonInt(mon.ID)}) {
		t.Errorf("agency: %+v %+v", it.Changes, it.StatusPage)
	}

	p, _ = Map(&Account{Monitors: []Monitor{mon}, StatusPages: []StatusPage{page}}, Target{Plan: proPlan})
	it = item(t, p, "ur:status_page:7")
	if it.StatusPage.CustomDomain != "" || len(it.Changes) != len(want)+1 {
		t.Errorf("pro keeps no domain and says so: %+v %+v", it.Changes, it.StatusPage)
	}
}

// A paused UptimeRobot window isn't in effect; moving it as an active window would silence alerts.
func TestPausedMaintenanceWindowDoesNotMove(t *testing.T) {
	w := MaintenanceWindow{ID: 6, Name: "Paused", Interval: "daily", Date: ptr("2026-12-20"), Time: "03:00:00", Duration: 30,
		AutoAddMonitors: true, Status: "paused"}
	p, _ := Map(&Account{Maintenance: []MaintenanceWindow{w}}, Target{Plan: proPlan})
	if it := item(t, p, "ur:maintenance:6"); it.Outcome != imports.OutcomeCantMove || it.Maintenance != nil || len(it.Changes) != 1 {
		t.Errorf("%+v", it)
	}
}

func TestIntegrationWithoutAnAddressDoesNotMove(t *testing.T) {
	in := Integration{ID: 3100, Type: "Slack", Status: "Active", FriendlyName: "Empty", Value: "  "}
	p, secrets := Map(&Account{Integrations: []Integration{in}}, Target{Plan: proPlan})
	if it := item(t, p, "ur:integration:3100"); it.Outcome != imports.OutcomeCantMove || it.Destination != nil || len(secrets) != 0 {
		t.Errorf("%+v, secrets %d", it, len(secrets))
	}
}

func TestAContactAssignedTwiceIsLinkedOnce(t *testing.T) {
	mon := baseMonitor(t, func(m *Monitor) {
		m.AssignedAlertContacts = []AssignedContact{{AlertContactID: 1001}, {AlertContactID: 1001, Threshold: 2}}
	})
	p, _ := Map(&Account{Monitors: []Monitor{mon}, Contacts: decodeData[Contact](t, "alert_contacts.json")}, Target{Plan: proPlan})
	if got := item(t, p, "ur:monitor:"+jsonInt(mon.ID)).Monitor.Destinations; !slices.Equal(got, []string{"ur:contact:1001"}) {
		t.Errorf("destinations: %v", got)
	}
}
