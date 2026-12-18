package notifications

import (
	"strconv"
	"time"

	"hawkeye/internal/agentversion"
	"hawkeye/internal/email"
)

// Private location alerts (docs/plan-private-locations.md, "Offline handling"): a location's agent stopped calling in, or called in again.
// While a location is offline its monitors aren't checked from it: nothing is recorded, no incident opens or resolves, and uptime treats the
// time as no data. The alerts say that, so nobody reads silence as "all is well".

func (a Alert) isLocation() bool {
	return a.Event == EventLocationOffline || a.Event == EventLocationOnline
}

func locationLink(a Alert) string { return a.AppBaseURL + "/private-locations" }

// locationMonitors is "3 monitors" or "1 monitor".
func locationMonitors(n int) string {
	if n == 1 {
		return "1 monitor"
	}
	return strconv.Itoa(n) + " monitors"
}

// notCheckedFromIt is "the 3 monitors that run from it aren't being checked from there", in the singular for one.
func notCheckedFromIt(n int) string {
	if n == 1 {
		return "the 1 monitor that runs from it isn't being checked from there"
	}
	return "the " + locationMonitors(n) + " that run from it aren't being checked from there"
}

func renderLocation(a Alert) email.Message {
	name := clean(a.LocationName)
	c := email.Content{
		ButtonLabel: "View private locations", ButtonURL: locationLink(a), AppBaseURL: a.AppBaseURL,
		Note:  "Manage who receives alerts: " + a.AppBaseURL + "/notifications",
		Facts: []email.Fact{{Label: "Private location", Value: name}},
	}
	if host := clean(a.LocationHost); host != "" {
		c.Facts = append(c.Facts, email.Fact{Label: "Agent host", Value: host})
	}
	c.Facts = append(c.Facts, email.Fact{Label: "Monitors running from it", Value: strconv.Itoa(a.LocationMonitors)})
	last := a.StartedAt.UTC().Format("2006-01-02 15:04 UTC")
	var subject string
	if a.Event == EventLocationOffline {
		subject = "HawkEye alert: private location " + name + " is offline"
		c.Tone = email.ToneAlert
		c.Preheader = "HawkEye hasn't heard from the agent at " + name + " since " + last + "."
		c.Heading = "Private location offline: " + name
		c.Paragraphs = []string{
			"HawkEye hasn't heard from the agent at " + name + " since " + last + ", so " + notCheckedFromIt(a.LocationMonitors) + ". Nothing is recorded for them from this location until the agent is back, and " +
				"the time doesn't count against their uptime.",
			"Check that the agent is running on its host and can reach HawkEye over HTTPS (outbound port 443). Its log says why it stopped, " +
				"if it knows.",
		}
		c.Facts = append(c.Facts, email.Fact{Label: "Last contact", Value: last})
		if a.LocationUpdateNeeded {
			c.Preheader = "The agent at " + name + " is too old, so HawkEye refuses it."
			c.Paragraphs = []string{
				"The agent at " + name + " runs version " + agentVersion(a) + ", older than HawkEye supports, so HawkEye refuses it and " +
					notCheckedFromIt(a.LocationMonitors) + ". Nothing is recorded for them from this location until the agent is updated, and " +
					"the time doesn't count against their uptime.",
				"Update the agent to version " + agentversion.Min + " or later: pull its image again and restart it, or replace " +
					"the binary with the latest release. It keeps its key.",
			}
			c.Facts = append(c.Facts, email.Fact{Label: "Agent version", Value: agentVersion(a)})
		}
	} else {
		subject = "HawkEye: private location " + name + " is back online"
		c.Tone = email.ToneSuccess
		c.Preheader = "The agent at " + name + " is calling in again."
		c.Heading = "Private location back online: " + name
		back := time.Now().UTC()
		if a.ResolvedAt != nil {
			back = a.ResolvedAt.UTC()
		}
		c.Paragraphs = []string{
			"The agent at " + name + " called in again at " + back.Format("2006-01-02 15:04 UTC") + ", after " + Duration(back.Sub(a.StartedAt)) +
				" without contact. Checks from this location have resumed.",
		}
		c.Facts = append(c.Facts, email.Fact{Label: "Offline for", Value: Duration(back.Sub(a.StartedAt))})
	}
	return c.Message(a.From, a.To, subject)
}

func locationChat(a Alert) chatMessage {
	name := clean(a.LocationName)
	m := chatMessage{Link: locationLink(a)}
	if host := clean(a.LocationHost); host != "" {
		m.Lines = append(m.Lines, "Agent host: "+host)
	}
	if a.Event == EventLocationOffline {
		m.Title, m.Tone = "🔌 Private location "+name+" is offline", toneBad
		if a.LocationUpdateNeeded {
			m.Lines = append(m.Lines, "Its agent runs version "+agentVersion(a)+", older than HawkEye supports: update it to "+
				agentversion.Min+" or later",
				locationMonitors(a.LocationMonitors)+" can't be checked from it until the agent is updated")
			return m
		}
		m.Lines = append(m.Lines, "No contact since "+a.StartedAt.UTC().Format("2006-01-02 15:04 UTC"),
			locationMonitors(a.LocationMonitors)+" can't be checked from it until the agent is back")
		return m
	}
	m.Title, m.Tone = "✅ Private location "+name+" is back online", toneGood
	if a.ResolvedAt != nil {
		m.Lines = append(m.Lines, "Offline for "+Duration(a.ResolvedAt.Sub(a.StartedAt))+"; checks from it have resumed")
	}
	return m
}

// PayloadLocation is set for location_offline and location_online events.
type PayloadLocation struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Host     string     `json:"agent_host,omitempty"`
	Monitors int        `json:"monitors"`   // how many monitors run from the location
	LastSeen time.Time  `json:"offline_at"` // the agent's last contact before it went silent
	BackAt   *time.Time `json:"online_at"`  // its first contact afterward (location_online)
	// UpdateNeeded: the agent is older than HawkEye supports, so HawkEye refuses it (location_offline); Version is what it reports.
	UpdateNeeded bool   `json:"update_needed,omitempty"`
	Version      string `json:"agent_version,omitempty"`
}

// agentVersion is the version the location's agent reports, or "unknown".
func agentVersion(a Alert) string {
	if v := clean(a.LocationVersion); v != "" {
		return v
	}
	return "unknown"
}

func locationPayload(a Alert) *PayloadLocation {
	p := &PayloadLocation{ID: a.LocationID, Name: a.LocationName, Host: a.LocationHost, Monitors: a.LocationMonitors, LastSeen: a.StartedAt.UTC(),
		UpdateNeeded: a.LocationUpdateNeeded && a.Event == EventLocationOffline}
	if p.UpdateNeeded {
		p.Version = a.LocationVersion
	}
	if a.ResolvedAt != nil {
		r := a.ResolvedAt.UTC()
		p.BackAt = &r
	}
	return p
}
