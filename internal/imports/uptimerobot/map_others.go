package uptimerobot

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"hawkeye/internal/imports"
	"hawkeye/internal/maintenance"
	"hawkeye/internal/monitors"
	"hawkeye/internal/notifications"
)

// contact maps a personal alert contact (email, SMS, voice). Contacts never activated are skipped: they never received an alert.
func (m *mapper) contact(c Contact) {
	if c.Status == "NotActivated" {
		return
	}
	r := ref("contact", c.ID)
	label := c.Value
	if c.FriendlyName != nil && strings.TrimSpace(*c.FriendlyName) != "" {
		label = strings.TrimSpace(*c.FriendlyName)
	}
	if c.Type != "Email" {
		m.add(imports.Item{Ref: r, Kind: imports.KindDestination, Name: label, Outcome: imports.OutcomeCantMove,
			Changes: []imports.Change{{Reason: imports.ReasonContactSMSVoiceApp,
				Text: "HawkEye has no text message, call or app alerts yet; your email destinations get the alerts."}}})
		return
	}
	m.add(imports.Item{Ref: r, Kind: imports.KindDestination, Name: label,
		Destination: &imports.DestinationDraft{Channel: notifications.ChannelEmail, Label: label, Email: strings.TrimSpace(c.Value)}})
	m.dest[c.ID] = r
}

// chatChannels are the integrations that move as they are; their webhook address or key is a secret.
var chatChannels = map[string]string{
	"Slack":     notifications.ChannelSlack,
	"MSTeams":   notifications.ChannelTeams,
	"Discord":   notifications.ChannelDiscord,
	"Pagerduty": notifications.ChannelPagerDuty,
	"Webhook":   notifications.ChannelWebhook,
}

// integration maps Slack and the rest.
func (m *mapper) integration(in Integration) {
	if in.Status == "NotActivated" {
		return
	}
	r := ref("integration", in.ID)
	label := strings.TrimSpace(in.FriendlyName)
	if label == "" {
		label = in.Type
	}
	cantMove := func(reason imports.Reason, text string) {
		m.add(imports.Item{Ref: r, Kind: imports.KindDestination, Name: label, Outcome: imports.OutcomeCantMove,
			Changes: []imports.Change{{Reason: reason, Text: text}}})
	}
	if _, chat := chatChannels[in.Type]; (chat || in.Type == "Mattermost") && strings.TrimSpace(in.Value) == "" {
		cantMove("", "It has no address to send alerts to.")
		return
	}
	draft := func(channel string) imports.Item {
		m.s[r] = strings.TrimSpace(in.Value)
		return imports.Item{Ref: r, Kind: imports.KindDestination, Name: label,
			Destination: &imports.DestinationDraft{Channel: channel, Label: label, HasSecret: true}}
	}

	switch channel, ok := chatChannels[in.Type]; {
	case ok:
		it := draft(channel)
		if in.Type == "Webhook" {
			text := "HawkEye sends its own signed JSON, not UptimeRobot's payload: update whatever receives it."
			if len(in.CustomHeaders) > 0 {
				text += " Its custom headers don't move."
			}
			it.Changes = append(it.Changes, imports.Change{Reason: imports.ReasonWebhookPayload, Text: text})
		}
		m.add(it)
		m.dest[in.ID] = r
	case in.Type == "Telegram":
		cantMove(imports.ReasonContactTelegram, "Connect Telegram in HawkEye: it uses its own bot, through a one-time link.")
	case in.Type == "Mattermost":
		m.add(draft(notifications.ChannelSlack))
		m.dest[in.ID] = r
		m.p.Ask(imports.ReasonContactIntegration, r, "Mattermost accepts Slack-style messages, so HawkEye can send its Slack alerts there.",
			"Send Slack-style alerts")
	default: // Zapier, GoogleChat, Splunk, PushBullet, Pushover and anything new
		cantMove(imports.ReasonContactIntegration, fmt.Sprintf("HawkEye can't send alerts to %s.", in.Type))
	}
}

// alerts links a monitor to the destinations that move, and carries over the alert delay.
func (m *mapper) alerts(mon Monitor, it *imports.Item) {
	delay, repeats := 0, false
	for _, ac := range mon.AssignedAlertContacts {
		if r, ok := m.dest[ac.AlertContactID]; ok && !slices.Contains(it.Monitor.Destinations, r) {
			it.Monitor.Destinations = append(it.Monitor.Destinations, r)
		}
		if ac.Threshold > 0 && (delay == 0 || ac.Threshold < delay) {
			delay = ac.Threshold
		}
		repeats = repeats || ac.Recurrence > 0
	}
	if delay > 0 {
		delay = min(delay, monitors.MaxAlertDelayMinutes)
		it.Monitor.Input.AlertDelayMinutes = &delay
		it.Changes = append(it.Changes, imports.Change{Text: fmt.Sprintf(
			"Alerts wait %s before sending, to every destination (UptimeRobot set this per contact).", plural(delay, "minute"))})
	}
	if repeats {
		it.Changes = append(it.Changes, imports.Change{Reason: imports.ReasonAlertRecurrence,
			Text: "HawkEye sends one alert per outage and one on recovery, not repeated reminders."})
	}
}

// maintenance maps a window: once, daily and weekly move; monthly is offered as weekly on the same weekday. Times are read as UTC (the API
// gives none), so each says to check its start time.
func (m *mapper) maintenance(w MaintenanceWindow, moved map[int64][]string) {
	r := ref("maintenance", w.ID)
	name := strings.TrimSpace(w.Name)
	if !m.t.Plan.MaintenanceEnabled {
		m.add(imports.Item{Ref: r, Kind: imports.KindMaintenance, Name: name, Outcome: imports.OutcomeCantMove,
			Changes: []imports.Change{{Reason: imports.ReasonMaintenanceNeedsPlan, Text: "Maintenance windows come with the Pro and Agency plans."}}})
		return
	}
	if strings.EqualFold(w.Status, "paused") {
		// HawkEye has no paused windows: moving it would start silencing alerts.
		m.add(imports.Item{Ref: r, Kind: imports.KindMaintenance, Name: name, Outcome: imports.OutcomeCantMove,
			Changes: []imports.Change{{Text: "It is paused in UptimeRobot; add it in HawkEye when you need it."}}})
		return
	}
	start, err := windowStart(w)
	if err != nil {
		m.add(imports.Item{Ref: r, Kind: imports.KindMaintenance, Name: name, Outcome: imports.OutcomeCantMove,
			Changes: []imports.Change{{Text: "Its start date or time can't be read."}}})
		return
	}
	draft := func(ref string, starts time.Time, repeat string) imports.Item {
		in := maintenance.Input{Name: truncate(name, maxName), StartsAt: starts, DurationMinutes: w.Duration, Repeat: repeat}
		d := &imports.MaintenanceDraft{Monitors: []string{}}
		if w.AutoAddMonitors || (len(w.MonitorIDs) == 1 && w.MonitorIDs[0] == 0) {
			in.AllMonitors = true
		} else {
			for _, id := range w.MonitorIDs {
				d.Monitors = append(d.Monitors, moved[id]...)
			}
		}
		d.Input = in
		return imports.Item{Ref: ref, Kind: imports.KindMaintenance, Name: name, Maintenance: d, Changes: []imports.Change{{Text: fmt.Sprintf(
			"UptimeRobot doesn't say which time zone it uses; this starts at %s UTC. Check the time.", starts.Format("15:04"))}}}
	}
	// days: one HawkEye window per day, suffixed when there are several.
	perDay := func(days []int, next func(int) time.Time, ask bool) {
		for _, day := range days {
			dr := r
			if len(days) > 1 {
				dr = r + ":" + strconv.Itoa(day)
			}
			m.add(draft(dr, next(day), maintenance.RepeatWeekly))
			if ask {
				m.p.Ask(imports.ReasonMaintenanceMonthly, dr, "HawkEye has no monthly maintenance windows.", "Repeat weekly on that weekday")
			}
		}
	}
	switch strings.ToLower(w.Interval) {
	case "once":
		m.add(draft(r, start, maintenance.RepeatNone))
	case "daily":
		m.add(draft(r, start, maintenance.RepeatDaily))
	case "weekly":
		days := w.Days
		if len(days) == 0 {
			days = []int{isoWeekday(start)}
		}
		perDay(days, func(d int) time.Time { return nextWeekday(start, d) }, false)
	case "monthly":
		days := w.Days
		if len(days) == 0 {
			days = []int{start.Day()}
		}
		perDay(days, func(d int) time.Time { return nextMonthDay(start, d) }, true)
	default:
		m.add(imports.Item{Ref: r, Kind: imports.KindMaintenance, Name: name, Outcome: imports.OutcomeCantMove,
			Changes: []imports.Change{{Text: fmt.Sprintf("HawkEye can't repeat a window %q.", w.Interval)}}})
	}
}

func windowStart(w MaintenanceWindow) (time.Time, error) {
	if w.Date == nil {
		return time.Time{}, fmt.Errorf("no date")
	}
	clock := w.Time
	if len(clock) == 5 {
		clock += ":00"
	}
	return time.ParseInLocation("2006-01-02 15:04:05", *w.Date+" "+clock, time.UTC)
}

// isoWeekday is 1 (Monday) to 7 (Sunday), as UptimeRobot counts.
func isoWeekday(t time.Time) int {
	if t.Weekday() == time.Sunday {
		return 7
	}
	return int(t.Weekday())
}

// nextWeekday is the first day on or after t that falls on day (1 Monday to 7 Sunday), at t's time.
func nextWeekday(t time.Time, day int) time.Time {
	return t.AddDate(0, 0, ((day-isoWeekday(t))%7+7)%7)
}

// nextMonthDay is the first date on or after t that is the day'th of its month, at t's time.
func nextMonthDay(t time.Time, day int) time.Time {
	for i := 0; i < 48; i++ {
		y, mo, _ := t.Date()
		c := time.Date(y, mo+time.Month(i), day, t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
		if c.Day() == day && !c.Before(t) {
			return c
		}
	}
	return t
}

// statusPage maps a status page. It is saved unpublished, so the person can check it before it is public.
func (m *mapper) statusPage(sp StatusPage, moved map[int64][]string) {
	name := strings.TrimSpace(sp.FriendlyName)
	d := &imports.StatusPageDraft{Name: truncate(name, maxName), Monitors: []string{}}
	if len(sp.MonitorIDs) == 1 && sp.MonitorIDs[0] == 0 {
		d.AllMonitors = true // UptimeRobot's "all monitors"
	} else {
		for _, id := range sp.MonitorIDs {
			d.Monitors = append(d.Monitors, moved[id]...)
		}
	}
	it := imports.Item{Ref: ref("status_page", sp.ID), Kind: imports.KindStatusPage, Name: name, StatusPage: d}
	if sp.IsPasswordSet {
		it.Changes = append(it.Changes, imports.Change{Reason: imports.ReasonStatusPagePassword,
			Text: "HawkEye status pages have no password. It is saved unpublished: publish it only if it can be public."})
	}
	if sp.Subscription {
		it.Changes = append(it.Changes, imports.Change{Reason: imports.ReasonStatusPageSubs, Text: "Its email subscribers don't move yet."})
	}
	if sp.Logo != nil && strings.TrimSpace(*sp.Logo) != "" {
		it.Changes = append(it.Changes, imports.Change{Reason: imports.ReasonStatusPageLogo, Text: "Its logo doesn't move; add it in HawkEye."})
	}
	if sp.CustomDomain != nil && strings.TrimSpace(*sp.CustomDomain) != "" {
		if m.t.Plan.MaxStatusPageDomains > 0 {
			d.CustomDomain = strings.ToLower(strings.TrimSpace(*sp.CustomDomain))
		} else {
			it.Changes = append(it.Changes, imports.Change{Text: "Your own domain for status pages comes with the Agency plan; it moves on HawkEye's address."})
		}
	}
	m.add(it)
}

// movedMonitors lists, per UptimeRobot monitor, the refs of the HawkEye monitors it became (a DNS monitor can become several).
func (m *mapper) movedMonitors() map[int64][]string {
	out := map[int64][]string{}
	for _, it := range m.p.Items {
		if it.Kind != imports.KindMonitor || it.Monitor == nil {
			continue
		}
		parts := strings.SplitN(strings.TrimPrefix(it.Ref, "ur:monitor:"), ":", 2)
		if id, err := strconv.ParseInt(parts[0], 10, 64); err == nil {
			out[id] = append(out[id], it.Ref)
		}
	}
	return out
}
