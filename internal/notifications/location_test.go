package notifications

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"hawkeye/internal/agentversion"
)

func locationAlert(event string) Alert {
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	a := Alert{Event: event, LocationID: "l1", LocationName: "Office", LocationHost: "ops-box", LocationMonitors: 3, StartedAt: start,
		AppBaseURL: "https://app.example.com", From: "alerts@example.com", To: "ops@example.com"}
	if event == EventLocationOnline {
		back := start.Add(47 * time.Minute)
		a.ResolvedAt = &back
	}
	return a
}

func TestLocationEmails(t *testing.T) {
	off := Render(locationAlert(EventLocationOffline))
	if off.Subject != "HawkEye alert: private location Office is offline" {
		t.Fatalf("subject %q", off.Subject)
	}
	for _, want := range []string{"since 2026-12-01 09:00 UTC", "3 monitors", "doesn't count against their uptime", "ops-box",
		"https://app.example.com/private-locations"} {
		if !strings.Contains(off.Text, want) {
			t.Errorf("offline email lacks %q:\n%s", want, off.Text)
		}
	}
	on := Render(locationAlert(EventLocationOnline))
	if on.Subject != "HawkEye: private location Office is back online" {
		t.Fatalf("subject %q", on.Subject)
	}
	for _, want := range []string{"called in again at 2026-12-01 09:47 UTC", "47m", "resumed"} {
		if !strings.Contains(on.Text, want) {
			t.Errorf("online email lacks %q:\n%s", want, on.Text)
		}
	}
	one := locationAlert(EventLocationOffline)
	one.LocationMonitors = 1
	if !strings.Contains(Render(one).Text, "the 1 monitor that runs from it isn't being checked") {
		t.Errorf("one monitor: %s", Render(one).Text)
	}
}

func TestLocationChatAndWebhook(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 48, 0, 0, time.UTC)
	if m := chatContent(locationAlert(EventLocationOffline), now); m.Title != "🔌 Private location Office is offline" || m.Link != "https://app.example.com/private-locations" {
		t.Fatalf("%+v", m)
	}
	if m := chatContent(locationAlert(EventLocationOnline), now); m.Title != "✅ Private location Office is back online" {
		t.Fatalf("%+v", m)
	}

	body, err := json.Marshal(buildWebhook(locationAlert(EventLocationOnline), now))
	if err != nil {
		t.Fatal(err)
	}
	var p map[string]any
	mustUnmarshal(t, body, &p)
	if p["monitor"] != nil || p["incident"] != nil {
		t.Fatalf("a location event carries no monitor or incident: %s", body)
	}
	loc, _ := p["location"].(map[string]any)
	if loc["id"] != "l1" || loc["name"] != "Office" || loc["agent_host"] != "ops-box" || loc["monitors"] != float64(3) ||
		loc["offline_at"] != "2026-12-01T09:00:00Z" || loc["online_at"] != "2026-12-01T09:47:00Z" {
		t.Fatalf("%s", body)
	}
	body, _ = json.Marshal(buildWebhook(locationAlert(EventLocationOffline), now))
	if !strings.Contains(string(body), `"online_at":null`) {
		t.Fatalf("offline payload: %s", body)
	}
}

func TestPagerDutyLocationOfflineResolvesWhenBack(t *testing.T) {
	_, off := pdBuild(t, locationAlert(EventLocationOffline))
	_, on := pdBuild(t, locationAlert(EventLocationOnline))
	if off.EventAction != "trigger" || on.EventAction != "resolve" || off.DedupKey != on.DedupKey || !strings.HasPrefix(off.DedupKey, "hawkeye:location:l1:") {
		t.Fatalf("offline %+v, online %+v", off, on)
	}
	if off.Payload == nil || off.Payload.Source != "ops-box" || off.Payload.Severity != "error" || off.Payload.Class != EventLocationOffline {
		t.Fatalf("%+v", off.Payload)
	}
}

func TestAnOfflineLocationWhoseAgentIsTooOldSaysToUpdateIt(t *testing.T) {
	a := locationAlert(EventLocationOffline)
	a.LocationUpdateNeeded, a.LocationVersion = true, "0.9.3"
	off := Render(a)
	for _, want := range []string{"runs version 0.9.3, older than HawkEye supports", "version " + agentversion.Min + " or later",
		"3 monitors that run from it aren't being checked", "It keeps its key"} {
		if !strings.Contains(off.Text, want) {
			t.Errorf("email lacks %q:\n%s", want, off.Text)
		}
	}
	if strings.Contains(off.Text, "outbound port 443") {
		t.Errorf("the email still says to check the network:\n%s", off.Text)
	}
	now := time.Date(2026, 12, 1, 9, 48, 0, 0, time.UTC)
	m := chatContent(a, now)
	if !strings.Contains(strings.Join(m.Lines, "\n"), "update it to "+agentversion.Min+" or later") {
		t.Fatalf("chat: %+v", m)
	}
	body, _ := json.Marshal(buildWebhook(a, now))
	if !strings.Contains(string(body), `"update_needed":true`) || !strings.Contains(string(body), `"agent_version":"0.9.3"`) {
		t.Fatalf("webhook: %s", body)
	}
	// Back online, the location carries no update flag even if the alert was loaded while it still had one.
	on := locationAlert(EventLocationOnline)
	on.LocationUpdateNeeded, on.LocationVersion = true, "0.9.3"
	if body, _ := json.Marshal(buildWebhook(on, now)); strings.Contains(string(body), "update_needed") {
		t.Fatalf("online webhook: %s", body)
	}
}
