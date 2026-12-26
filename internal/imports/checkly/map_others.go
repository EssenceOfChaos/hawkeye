package checkly

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"hawkeye/internal/imports"
	"hawkeye/internal/maintenance"
	"hawkeye/internal/notifications"
)

// channel maps an alert channel. Its address is a secret, except an email's.
func (m *mapper) channel(c Channel) {
	r := ref("channel", strconv.FormatInt(c.ID, 10))
	label := channelLabel(c)
	cantMove := func(reason imports.Reason, text string) {
		m.add(imports.Item{Ref: r, Kind: imports.KindDestination, Name: label, Outcome: imports.OutcomeCantMove,
			Changes: []imports.Change{{Reason: reason, Text: text}}})
	}
	if c.SendFailure != nil && !*c.SendFailure && c.SendRecovery != nil && !*c.SendRecovery {
		// HawkEye sends every destination both, so moving it would start alerts someone turned off.
		cantMove("", "It is set to send no failure or recovery alerts in Checkly; add it in HawkEye if you want them.")
		return
	}
	var changes []imports.Change
	if c.SendFailure != nil && !*c.SendFailure || c.SendRecovery != nil && !*c.SendRecovery {
		changes = append(changes, imports.Change{Text: "HawkEye alerts it both when a monitor goes down and when it recovers."})
	}

	switch c.Type {
	case "EMAIL":
		n := 0
		for _, address := range strings.Split(c.Config.Address, ",") {
			if address = strings.TrimSpace(address); address == "" {
				continue
			}
			er := r
			if n++; n > 1 {
				er += ":" + strconv.Itoa(n)
			}
			m.add(imports.Item{Ref: er, Kind: imports.KindDestination, Name: address, Changes: slices.Clone(changes),
				Destination: &imports.DestinationDraft{Channel: notifications.ChannelEmail, Label: address, Email: address}})
			m.subscribe(c, er)
		}
		if n == 0 {
			cantMove("", "It has no address to send alerts to.")
		}
	case "SLACK", "WEBHOOK":
		channel, ok := webhookChannel(c)
		if !ok {
			cantMove("", "HawkEye can't send alerts to its address. Add it in HawkEye by hand.")
			return
		}
		if channel == notifications.ChannelWebhook {
			changes = append(changes, imports.Change{Reason: imports.ReasonWebhookPayload,
				Text: "HawkEye sends its own signed JSON, not the payload set in Checkly: update whatever receives it. Its headers and query parameters don't move."})
		}
		m.s[r] = strings.TrimSpace(c.Config.URL)
		m.add(imports.Item{Ref: r, Kind: imports.KindDestination, Name: label, Changes: changes,
			Destination: &imports.DestinationDraft{Channel: channel, Label: label, HasSecret: true}})
		m.subscribe(c, r)
	case "SMS", "CALL":
		cantMove(imports.ReasonContactSMSPhone, "HawkEye has no text message or phone alerts yet; your other destinations get the alerts.")
	case "SLACK_APP":
		cantMove(imports.ReasonContactIntegration, "It uses Checkly's own Slack app. Add Slack in HawkEye by hand.")
	case "PAGERDUTY":
		cantMove(imports.ReasonContactIntegration, "Add PagerDuty in HawkEye by hand, with your service's integration key.")
	case "OPSGENIE":
		cantMove(imports.ReasonContactIntegration, "HawkEye can't send alerts to Opsgenie.")
	default:
		cantMove(imports.ReasonContactIntegration, "HawkEye doesn't have this kind of alert channel.")
	}
}

// channelLabel names a channel without its address, which can be a secret. A phone number isn't shown either.
func channelLabel(c Channel) string {
	kinds := map[string]string{"EMAIL": "Email", "SLACK": "Slack", "SLACK_APP": "Slack app", "WEBHOOK": "Webhook", "SMS": "SMS", "CALL": "Phone call",
		"PAGERDUTY": "PagerDuty", "OPSGENIE": "Opsgenie"}
	name := strings.TrimSpace(c.Config.Name)
	for _, s := range []string{c.Config.Channel, c.Config.ServiceName, kinds[c.Type]} {
		if name == "" {
			name = strings.TrimSpace(s)
		}
	}
	if name == "" {
		name = "Alert channel"
	}
	return truncate(name, maxName)
}

// webhookChannel is the kind of HawkEye destination that takes the channel's address; not ok when none does, as with an address that uses a
// Checkly variable. Checkly sends to Discord and Teams through webhooks with a payload written for them, which HawkEye's JSON isn't.
func webhookChannel(c Channel) (channel string, ok bool) {
	if strings.Contains(c.Config.URL, "{{") || strings.Contains(c.Config.URL, "api.telegram.org") {
		return "", false
	}
	kinds := []string{notifications.ChannelSlack}
	if c.Type == "WEBHOOK" {
		kinds = append(kinds, notifications.ChannelDiscord, notifications.ChannelTeams, notifications.ChannelWebhook)
	}
	for _, k := range kinds {
		if _, _, err := notifications.ParseURL(k, c.Config.URL); err == nil {
			return k, true
		}
	}
	return "", false
}

// subscribe remembers that the checks and groups a channel is on alert the destination r.
func (m *mapper) subscribe(c Channel, r string) {
	for _, s := range c.Subscriptions {
		switch {
		case !s.Activated:
		case s.CheckID != nil:
			m.checkDest[*s.CheckID] = append(m.checkDest[*s.CheckID], r)
		case s.GroupID != nil:
			m.groupDest[*s.GroupID] = append(m.groupDest[*s.GroupID], r)
		}
	}
}

// destinations are the refs of the destinations a check alerts, its own and its group's.
func (m *mapper) destinations(c Check) []string {
	out := []string{}
	all := slices.Clone(m.checkDest[c.ID])
	if c.GroupID != nil {
		all = append(all, m.groupDest[*c.GroupID]...)
	}
	for _, r := range all {
		if !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

// usesSMSOrPhone reports whether an active check or group alerts by text message or phone, which HawkEye can't replace.
func usesSMSOrPhone(a *Account) bool {
	active := map[string]bool{}
	for _, c := range a.Checks {
		active[c.ID] = c.Activated
	}
	groups := map[int64]bool{}
	for _, g := range a.Groups {
		groups[g.ID] = g.Activated
	}
	for _, c := range a.Channels {
		if c.Type != "SMS" && c.Type != "CALL" {
			continue
		}
		for _, s := range c.Subscriptions {
			if s.Activated && (s.CheckID != nil && active[*s.CheckID] || s.GroupID != nil && groups[*s.GroupID]) {
				return true
			}
		}
	}
	return false
}

// maintenance maps a window: once, daily and weekly move; monthly is offered as weekly on the same weekday.
func (m *mapper) maintenance(w MaintenanceWindow) {
	r := ref("maintenance", strconv.FormatInt(w.ID, 10))
	name := strings.TrimSpace(w.Name)
	if name == "" {
		name = "Maintenance"
	}
	cantMove := func(reason imports.Reason, text string) {
		m.add(imports.Item{Ref: r, Kind: imports.KindMaintenance, Name: name, Outcome: imports.OutcomeCantMove,
			Changes: []imports.Change{{Reason: reason, Text: text}}})
	}
	starts, err1 := time.Parse(time.RFC3339, w.StartsAt)
	ends, err2 := time.Parse(time.RFC3339, w.EndsAt)
	minutes := int(ends.Sub(starts) / time.Minute)
	if err1 != nil || err2 != nil || minutes < 1 {
		cantMove("", "Its start or end can't be read.")
		return
	}
	repeat, monthly, ok := windowRepeat(w)
	stops, err := time.Parse(time.RFC3339, w.RepeatEndsAt)
	limited := err == nil
	if repeat == maintenance.RepeatNone && !m.now().Before(ends) || limited && !m.now().Before(stops) {
		cantMove("", "It is over.")
		return
	}
	if !m.t.Plan.MaintenanceEnabled {
		cantMove(imports.ReasonMaintenanceNeedsPlan, "Maintenance windows come with the Pro and Agency plans.")
		return
	}
	if !ok {
		cantMove("", "HawkEye's maintenance windows repeat every day or every week, and this one doesn't.")
		return
	}
	d := &imports.MaintenanceDraft{Monitors: []string{}, Input: maintenance.Input{Name: truncate(name, maxName), StartsAt: starts.UTC(),
		DurationMinutes: minutes, Repeat: repeat, AllMonitors: w.PauseAllChecks || w.SilenceAllAlerts}}
	if minutes > maintenance.MaxDurationMinutes {
		cantMove("", "It is longer than 7 days, the longest HawkEye allows.")
		return
	}
	if repeat == maintenance.RepeatDaily && minutes >= 24*60 || repeat == maintenance.RepeatWeekly && minutes >= 7*24*60 {
		cantMove("", "It lasts until it repeats, so its checks would never alert.")
		return
	}
	if !d.Input.AllMonitors {
		if d.Monitors = m.tagged(append(slices.Clone(w.Tags), w.SilenceAlertsTags...)); len(d.Monitors) == 0 {
			cantMove("", "None of the checks it covers move.")
			return
		}
	}
	it := imports.Item{Ref: r, Kind: imports.KindMaintenance, Name: name, Maintenance: d}
	if d.Input.AllMonitors {
		it.Changes = append(it.Changes, imports.Change{Text: "It covers every monitor in HawkEye, not only the ones from Checkly."})
	}
	if repeat != maintenance.RepeatNone {
		if limited {
			it.Changes = append(it.Changes, imports.Change{
				Text: fmt.Sprintf("HawkEye repeats it until you delete it; in Checkly it stops on %s.", stops.UTC().Format("January 2, 2006"))})
		}
		if shifts(w.Timezone, starts) {
			it.Changes = append(it.Changes, imports.Change{
				Text: "It starts at the same time in UTC all year, so your local time moves by an hour when the clocks change."})
		}
	}
	m.add(it)
	if monthly {
		m.p.Ask(imports.ReasonMaintenanceMonthly, r, "HawkEye has no monthly maintenance windows.", "Repeat weekly on that weekday")
	}
}

// windowRepeat is how HawkEye would repeat a window. A monthly one is offered as a weekly one; not ok when neither HawkEye repeat fits.
func windowRepeat(w MaintenanceWindow) (repeat string, monthly, ok bool) {
	if cron := strings.Fields(w.RepeatCron); len(cron) > 0 {
		// Checkly allows one minute and one hour, so only the days can vary.
		if len(cron) != 5 || cron[2] != "*" || cron[3] != "*" {
			return "", false, false
		}
		if cron[4] == "*" {
			return maintenance.RepeatDaily, false, true
		}
		return maintenance.RepeatWeekly, false, !strings.ContainsAny(cron[4], ",-/*")
	}
	switch every := max(w.RepeatInterval, 1); {
	case w.RepeatUnit == "":
		return maintenance.RepeatNone, false, true
	case w.RepeatUnit == "DAY" && every == 1:
		return maintenance.RepeatDaily, false, true
	case w.RepeatUnit == "DAY" && every == 7, w.RepeatUnit == "WEEK" && every == 1:
		return maintenance.RepeatWeekly, false, true
	case w.RepeatUnit == "MONTH" && every == 1:
		return maintenance.RepeatWeekly, true, true
	}
	return "", false, false
}

// shifts reports whether a time zone's clocks change during the year, so a window kept in UTC drifts from it. One we don't know might.
func shifts(zone string, t time.Time) bool {
	if zone == "" {
		return false
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return true
	}
	_, winter := time.Date(t.Year(), time.January, 1, 0, 0, 0, 0, loc).Zone()
	_, summer := time.Date(t.Year(), time.July, 1, 0, 0, 0, 0, loc).Zone()
	return winter != summer
}

// tagged are the refs of the moved monitors whose Checkly check has one of tags.
func (m *mapper) tagged(tags []string) []string {
	moved := map[string]bool{}
	for _, it := range m.p.Items {
		moved[it.Ref] = it.Monitor != nil && it.Outcome != imports.OutcomeCantMove
	}
	out := []string{}
	for _, c := range m.a.Checks {
		if r := ref("monitor", c.ID); moved[r] && slices.ContainsFunc(c.Tags, func(t string) bool { return slices.Contains(tags, t) }) {
			out = append(out, r)
		}
	}
	return out
}

func (m *mapper) statusPage(sp StatusPage) {
	name := strings.TrimSpace(sp.Name)
	if name == "" {
		name = "Status page"
	}
	m.add(imports.Item{Ref: ref("status_page", sp.ID), Kind: imports.KindStatusPage, Name: name, Outcome: imports.OutcomeCantMove,
		Changes: []imports.Change{{Reason: imports.ReasonStatusPageServices,
			Text: "Checkly's status pages list services that aren't linked to checks. Make a new page in HawkEye and choose its monitors."}}})
}

// refused notes each list the key couldn't read.
func (m *mapper) refused() {
	for _, list := range m.a.Refused {
		text := "so add them in HawkEye by hand"
		switch list {
		case ListPlan:
			continue // only the price comparison needs it
		case ListVariables:
			text = "so checks that use one can't move"
		case ListGroups:
			text = "so checks in a group start paused"
		}
		m.p.Notes = append(m.p.Notes, imports.Note{Text: fmt.Sprintf("This key couldn't read your %s, %s.", list, text)})
	}
}

func (m *mapper) now() time.Time {
	if m.t.Now.IsZero() {
		return time.Now()
	}
	return m.t.Now
}
