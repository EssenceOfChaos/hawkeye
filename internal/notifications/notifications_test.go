package notifications

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRenderOutage(t *testing.T) {
	m := Render(Alert{Event: EventOutage, MonitorName: "Client Site", MonitorURL: "https://client.example.com/",
		Cause: "Received HTTP 503", StartedAt: time.Date(2026, 10, 12, 14, 30, 0, 0, time.UTC),
		AppBaseURL: "https://app.example.com", To: "me@example.com", From: "alerts@example.com"})
	for _, want := range []string{"repeated failures while checking Client Site", "https://client.example.com/", "2026-10-12 14:30 UTC", "Received HTTP 503", "https://app.example.com/incidents", "/notifications"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("body missing %q:\n%s", want, m.Text)
		}
	}
	if m.Subject != "HawkEye alert: Client Site may be offline" || m.To != "me@example.com" || m.From != "alerts@example.com" {
		t.Fatalf("%+v", m)
	}
}

func TestRenderRecoveryIncludesDuration(t *testing.T) {
	start := time.Date(2026, 10, 12, 14, 30, 0, 0, time.UTC)
	end := start.Add(2*time.Hour + 5*time.Minute)
	m := Render(Alert{Event: EventRecovery, MonitorName: "Site", MonitorURL: "https://x.example.com", StartedAt: start, ResolvedAt: &end, AppBaseURL: "https://a"})
	if m.Subject != "HawkEye recovery: Site is back online" || !strings.Contains(m.Text, "2h 5m") {
		t.Fatalf("%+v", m)
	}
}

func TestRenderCannotInjectHeadersOrLines(t *testing.T) {
	m := Render(Alert{Event: EventOutage, MonitorName: "x\r\nBcc: evil@example.com\r\n\r\nbody", MonitorURL: "https://a.example.com/\nInjected: yes",
		Cause: "line1\r\nline2", AppBaseURL: "https://a"})
	if strings.ContainsAny(m.Subject, "\r\n") {
		t.Fatalf("subject contains a line break: %q", m.Subject)
	}
	for _, line := range strings.Split(m.Text, "\n") {
		if strings.HasPrefix(line, "Bcc:") || strings.HasPrefix(line, "Injected:") {
			t.Fatalf("injected line in body: %q", line)
		}
	}
}

func TestDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		30 * time.Second: "30s", 5 * time.Minute: "5m", 90 * time.Minute: "1h 30m", 49 * time.Hour: "2d 1h",
	} {
		if got := Duration(d); got != want {
			t.Errorf("%v: %q want %q", d, got, want)
		}
	}
}

func TestDefaultBackoffGrowsAndSaturates(t *testing.T) {
	prev := time.Duration(0)
	for a := 1; a <= 5; a++ {
		if d := DefaultBackoff(a); d <= prev {
			t.Fatalf("backoff must increase: attempt %d = %v", a, d)
		} else {
			prev = d
		}
	}
	if DefaultBackoff(50) != DefaultBackoff(5) || DefaultBackoff(0) != DefaultBackoff(1) {
		t.Fatal("out-of-range attempts must clamp")
	}
}

// ALERT_PREVIEW_DIR=/some/dir go test ./internal/notifications -run TestWriteAlertPreview writes the real outage and recovery emails (as built by Render)
// as .html files for a look in a browser, or for the landing page screenshot (scripts/screenshots). ALERT_PREVIEW_BASE is where /email/hawkeye-logo.png is served.
func TestWriteAlertPreview(t *testing.T) {
	dir := os.Getenv("ALERT_PREVIEW_DIR")
	if dir == "" {
		t.Skip("set ALERT_PREVIEW_DIR to write preview files")
	}
	base := os.Getenv("ALERT_PREVIEW_BASE")
	if base == "" {
		base = "https://app.example.com"
	}
	started := time.Date(2026, 10, 19, 14, 11, 0, 0, time.UTC)
	resolved := started.Add(14 * time.Minute)
	for name, a := range map[string]Alert{
		"alert-outage":   {Event: EventOutage, MonitorName: "Checkout", MonitorURL: "https://shop.example.com/checkout", Cause: "Request timed out", StartedAt: started, AppBaseURL: base, From: "alerts@hawkeye.observer", To: "owner@example.com"},
		"alert-test":     {Event: EventTest, To: "owner@example.com", From: "alerts@hawkeye.observer", AppBaseURL: base, RequestedBy: "owner@example.com", SentAt: started},
		"alert-recovery": {Event: EventRecovery, MonitorName: "Checkout", MonitorURL: "https://shop.example.com/checkout", StartedAt: started, ResolvedAt: &resolved, AppBaseURL: base, From: "alerts@hawkeye.observer", To: "owner@example.com"},
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".html"), []byte(Render(a).HTML), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTestAlertEmailIsUnmistakablyATest(t *testing.T) {
	m := Render(Alert{Event: EventTest, To: "ops@example.com", From: "alerts@example.com", AppBaseURL: "https://app.example.com", RequestedBy: "owner@example.com",
		SentAt: time.Date(2026, 10, 19, 15, 4, 0, 0, time.UTC)})
	if m.Subject != "HawkEye test alert" || m.To != "ops@example.com" || m.From != "alerts@example.com" {
		t.Fatalf("%+v", m)
	}
	for _, want := range []string{"Your alerts are working", "this is a test alert", "Nothing is wrong", "ops@example.com", "owner@example.com", "2026-10-19 15:04 UTC", "https://app.example.com/notifications"} {
		if !strings.Contains(strings.ToLower(m.Text), strings.ToLower(want)) {
			t.Errorf("text missing %q:\n%s", want, m.Text)
		}
	}
	// Nothing that reads like a real outage. (The closing note describes real alerts, so "may be offline" may appear there; the subject, heading and facts must not.)
	top := m.Text[:strings.Index(m.Text, "Sent to")]
	for _, notWanted := range []string{"may be offline", "repeated failures", "Incident", "Detected at", "Website:"} {
		if strings.Contains(top, notWanted) || strings.Contains(m.Subject, notWanted) {
			t.Errorf("a test alert must not say %q up front", notWanted)
		}
	}
	if strings.Contains(m.Text, "Website:") || strings.Contains(m.Text, "Incident status") {
		t.Error("a test alert has no website or incident")
	}
	if strings.Contains(m.HTML, "#ff8a80") || strings.Contains(m.HTML, "#56d364") {
		t.Error("a test alert uses the brand gold, never the outage red or recovery green")
	}
	if !strings.Contains(m.HTML, "#e8b95e") {
		t.Error("a test alert should carry the gold accent")
	}
	// Who asked is optional; without it the line is simply absent.
	if strings.Contains(Render(Alert{Event: EventTest, To: "a@example.com", AppBaseURL: "https://app.example.com"}).Text, "Requested by") {
		t.Error("no requester, no line")
	}
}

func TestRenderDomainExpiry(t *testing.T) {
	expires := time.Now().Add(20 * 24 * time.Hour)
	a := Alert{Event: EventDomainExpiry, DomainName: "example.com", DomainExpiresAt: expires, DomainBucket: 30, AppBaseURL: "https://app.example.com", To: "me@example.com", From: "alerts@example.com"}
	m := Render(a)
	if !strings.HasPrefix(m.Subject, "HawkEye reminder: the domain example.com expires in 19 days") && !strings.HasPrefix(m.Subject, "HawkEye reminder: the domain example.com expires in 20 days") {
		t.Fatalf("subject %q", m.Subject)
	}
	for _, want := range []string{"example.com", expires.UTC().Format("2006-01-02 15:04 UTC"), "https://app.example.com/domains", "remind you again"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("body missing %q:\n%s", want, m.Text)
		}
	}
	if strings.Contains(m.HTML, "#ff8a80") {
		t.Error("a 30-day warning is not urgent enough for the alert color")
	}

	a.DomainBucket = 1
	a.DomainExpiresAt = time.Now().Add(6 * time.Hour)
	m = Render(a)
	if m.Subject != "HawkEye reminder: the domain example.com expires within a day" || !strings.Contains(m.HTML, "#ff8a80") || strings.Contains(m.Text, "remind you again") {
		t.Fatalf("%q\n%s", m.Subject, m.Text)
	}

	a.DomainBucket = 0
	a.DomainExpiresAt = time.Now().Add(-time.Hour)
	m = Render(a)
	if m.Subject != "HawkEye alert: the domain example.com has expired" || !strings.Contains(m.Text, "Expired") {
		t.Fatalf("%q\n%s", m.Subject, m.Text)
	}
}

func TestRenderDomainExpiryCannotInjectLines(t *testing.T) {
	m := Render(Alert{Event: EventDomainExpiry, DomainName: "x.com\r\nBcc: evil@example.com", DomainExpiresAt: time.Now().Add(time.Hour), DomainBucket: 1, AppBaseURL: "https://a"})
	if strings.ContainsAny(m.Subject, "\r\n") {
		t.Fatalf("subject contains a line break: %q", m.Subject)
	}
	for _, line := range strings.Split(m.Text, "\n") {
		if strings.HasPrefix(line, "Bcc:") {
			t.Fatalf("injected line in body: %q", line)
		}
	}
}

func TestRenderSlowResponseAlerts(t *testing.T) {
	start := time.Date(2026, 11, 2, 9, 15, 0, 0, time.UTC)
	end := start.Add(25 * time.Minute)
	base := Alert{MonitorID: "m1", MonitorName: "Shop", MonitorURL: "https://shop.example.com", StartedAt: start, SlowThresholdMs: 2000, SlowPeakMs: 4350,
		AppBaseURL: "https://app.example.com", To: "me@example.com", From: "alerts@example.com"}

	slow := base
	slow.Event = EventSlow
	m := Render(slow)
	if m.Subject != "HawkEye alert: Shop is responding slowly" {
		t.Fatalf("%q", m.Subject)
	}
	for _, want := range []string{"The website is online", "2,000 ms", "4,350 ms", "2026-11-02 09:15 UTC", "https://app.example.com/monitors/m1"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("slow alert missing %q:\n%s", want, m.Text)
		}
	}
	if strings.Contains(m.Text, "offline") {
		t.Error("a slow site is not offline; the alert must not say so")
	}

	back := base
	back.Event, back.ResolvedAt = EventSlowRecovery, &end
	m = Render(back)
	if m.Subject != "HawkEye: Shop is responding normally again" || !strings.Contains(m.Text, "25m") {
		t.Fatalf("%q\n%s", m.Subject, m.Text)
	}

	c := chatContent(slow, end)
	if c.Title != "🐢 Shop is responding slowly" || c.Tone != toneWarning || c.Link != "https://app.example.com/monitors/m1" || !strings.Contains(c.Lines[0], "slowest 4,350 ms") {
		t.Fatalf("%+v", c)
	}
	if c := chatContent(back, end); c.Tone != toneGood || !strings.Contains(c.Lines[0], "after 25m") {
		t.Fatalf("%+v", c)
	}

	w := buildWebhook(back, end)
	if w.Event != "slow_recovery" || w.Slowdown == nil || w.Slowdown.ThresholdMs != 2000 || w.Slowdown.PeakMs != 4350 || w.Slowdown.ResolvedAt == nil ||
		w.Incident != nil || w.Monitor == nil || w.URL != "https://app.example.com/monitors/m1" {
		t.Fatalf("%+v", w)
	}
	if w := buildWebhook(slow, end); w.Slowdown == nil || w.Slowdown.ResolvedAt != nil {
		t.Fatalf("a slow event carries no end time: %+v", w.Slowdown)
	}
}

func TestMilliseconds(t *testing.T) {
	for ms, want := range map[int]string{0: "0 ms", 950: "950 ms", 1000: "1,000 ms", 12345: "12,345 ms", 1234567: "1,234,567 ms"} {
		if got := Milliseconds(ms); got != want {
			t.Errorf("%d: %q", ms, got)
		}
	}
}

func TestRenderDNSAlerts(t *testing.T) {
	start := time.Date(2026, 11, 5, 8, 0, 0, 0, time.UTC)
	end := start.Add(90 * time.Minute)
	base := Alert{MonitorType: "dns", MonitorID: "m1", MonitorName: "Mail records", MonitorURL: "example.com", StartedAt: start, AppBaseURL: "https://app"}

	down := base
	down.Event, down.Cause = EventOutage, `MX record for example.com does not match "mail.example.com"`
	msg := Render(down)
	if msg.Subject != "HawkEye alert: DNS check failing for Mail records" {
		t.Fatalf("subject = %q", msg.Subject)
	}
	for _, want := range []string{"example.com", "does not match", "/monitors/m1"} {
		if !strings.Contains(msg.Text, want) {
			t.Fatalf("text misses %q: %s", want, msg.Text)
		}
	}
	if strings.Contains(msg.Text, "offline") || strings.Contains(msg.Text, "Website") {
		t.Fatalf("a DNS alert is not about a website being offline: %s", msg.Text)
	}

	up := base
	up.Event, up.ResolvedAt = EventRecovery, &end
	if msg := Render(up); msg.Subject != "HawkEye recovery: DNS for Mail records is resolving correctly again" || !strings.Contains(msg.Text, "1h 30m") {
		t.Fatalf("recovery: %q %s", msg.Subject, msg.Text)
	}

	if p := buildWebhook(down, end); p.Monitor.Type != "dns" || p.Monitor.URL != "example.com" {
		t.Fatalf("webhook: %+v", p.Monitor)
	}
	if c := chatContent(down, end); c.Title != "🔴 DNS check failing for Mail records" || c.Target != "example.com" {
		t.Fatalf("chat: %+v", c)
	}
	if c := chatContent(up, end); !strings.Contains(c.Title, "resolving correctly again") || c.Lines[0] != "Failing for 1h 30m" {
		t.Fatalf("chat recovery: %+v", c)
	}
}

func TestRenderHeartbeatAlerts(t *testing.T) {
	start := time.Date(2026, 11, 3, 2, 0, 0, 0, time.UTC)
	end := start.Add(25 * time.Minute)
	base := Alert{MonitorType: "heartbeat", MonitorID: "m1", MonitorName: "Nightly backup", StartedAt: start, AppBaseURL: "https://app"}

	missed := base
	missed.Event, missed.Cause = EventOutage, "No ping since 2026-11-02 02:00 UTC"
	m := Render(missed)
	if m.Subject != "HawkEye alert: Nightly backup did not check in on time" || !strings.Contains(m.Text, "none arrived in time") ||
		!strings.Contains(m.Text, "https://app/monitors/m1") || strings.Contains(m.Text, "Website") {
		t.Fatalf("missed: %s\n%s", m.Subject, m.Text)
	}
	failed := base
	failed.Event, failed.Cause = EventOutage, "The job exited with status 3"
	if m := Render(failed); m.Subject != "HawkEye alert: Nightly backup reported a failure" || !strings.Contains(m.Text, "status 3") {
		t.Fatalf("failed: %s\n%s", m.Subject, m.Text)
	}
	tooLong := base
	tooLong.Event, tooLong.Cause = EventOutage, "Started at 2026-11-03 01:00 UTC and didn't finish within 1 hour"
	if m := Render(tooLong); m.Subject != "HawkEye alert: Nightly backup started but didn't finish in time" || !strings.Contains(m.Text, "maximum run time") ||
		!strings.Contains(m.Text, "didn't finish within 1 hour") {
		t.Fatalf("too long: %s\n%s", m.Subject, m.Text)
	}
	if c := chatContent(tooLong, end); c.Title != "🔴 Nightly backup started but didn't finish in time" {
		t.Fatalf("chat too long: %+v", c)
	}
	rec := base
	rec.Event, rec.ResolvedAt = EventRecovery, &end
	if m := Render(rec); m.Subject != "HawkEye recovery: Nightly backup is checking in again" || !strings.Contains(m.Text, "25m") {
		t.Fatalf("recovery: %s\n%s", m.Subject, m.Text)
	}

	if c := chatContent(failed, end); c.Title != "🔴 Nightly backup reported a failure" || c.Target != "" {
		t.Fatalf("chat: %+v", c)
	}
	if c := chatContent(rec, end); !strings.Contains(c.Title, "checking in again") {
		t.Fatalf("chat recovery: %+v", c)
	}
	if p := buildWebhook(missed, end); p.Monitor.Type != "heartbeat" || p.Monitor.URL != "" {
		t.Fatalf("webhook: %+v", p.Monitor)
	}
	if p := buildWebhook(Alert{Event: EventOutage, MonitorName: "Site", MonitorURL: "https://x"}, end); p.Monitor.Type != "http" {
		t.Fatalf("website webhook type: %+v", p.Monitor)
	}
}

// Scout holds an envelope with a red warning on every kind of outage alert, and a thumbs-up on the test alert. Recoveries, slowdowns and
// expiry warnings carry no picture.
func TestAlertEmailPictures(t *testing.T) {
	start := time.Date(2026, 11, 3, 2, 0, 0, 0, time.UTC)
	end := start.Add(25 * time.Minute)
	const base = "https://app"
	down, test := base+"/email/scout-monitor-down.png", base+"/email/scout-test-alert.png"
	cases := []struct {
		name string
		a    Alert
		want string // "" means no picture
	}{
		{"website outage", Alert{Event: EventOutage, MonitorName: "Site", MonitorURL: "https://x.example.com"}, down},
		{"DNS outage", Alert{Event: EventOutage, MonitorType: "dns", MonitorName: "Mail", MonitorURL: "example.com"}, down},
		{"missed heartbeat", Alert{Event: EventOutage, MonitorType: "heartbeat", MonitorName: "Backup", Cause: "No ping since 2026-11-02 02:00 UTC"}, down},
		{"failed heartbeat", Alert{Event: EventOutage, MonitorType: "heartbeat", MonitorName: "Backup", Cause: "The job exited with status 3"}, down},
		{"test alert", Alert{Event: EventTest, To: "ops@example.com"}, test},
		{"website recovery", Alert{Event: EventRecovery, MonitorName: "Site", MonitorURL: "https://x.example.com", ResolvedAt: &end}, ""},
		{"DNS recovery", Alert{Event: EventRecovery, MonitorType: "dns", MonitorName: "Mail", ResolvedAt: &end}, ""},
		{"heartbeat recovery", Alert{Event: EventRecovery, MonitorType: "heartbeat", MonitorName: "Backup", ResolvedAt: &end}, ""},
		{"slow", Alert{Event: EventSlow, MonitorName: "Site", MonitorURL: "https://x.example.com"}, ""},
		{"certificate expiry", Alert{Event: EventSSLExpiry, MonitorName: "Site", MonitorURL: "https://x.example.com", SSLExpiresAt: end.Add(72 * time.Hour), SSLBucket: 7}, ""},
		{"domain expiry", Alert{Event: EventDomainExpiry, DomainName: "example.com", DomainExpiresAt: end.Add(72 * time.Hour), DomainBucket: 7}, ""},
	}
	for _, c := range cases {
		c.a.StartedAt, c.a.AppBaseURL = start, base
		html := Render(c.a).HTML
		got := ""
		for _, p := range []string{down, test, base + "/email/scout-welcome.png"} {
			if strings.Contains(html, p) {
				got = p
			}
		}
		if got != c.want {
			t.Errorf("%s: picture %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRenderDNSChangeAlerts(t *testing.T) {
	start := time.Date(2026, 11, 22, 15, 14, 0, 0, time.UTC)
	end := start.Add(40 * time.Minute)
	base := Alert{MonitorID: "m1", MonitorName: "Mail", MonitorURL: "example.com", MonitorType: "dns", StartedAt: start, DNSRecordType: "MX",
		DNSBefore: []string{"mail.example.com"}, DNSAfter: []string{"mx.other.net"}, DNSStatus: "open",
		AppBaseURL: "https://app.example.com", To: "me@example.com", From: "alerts@example.com"}

	base.Event = EventDNSChange
	m := Render(base)
	if m.Subject != "HawkEye alert: DNS record changed for example.com" {
		t.Fatalf("%q", m.Subject)
	}
	for _, want := range []string{"MX record of example.com", "mail.example.com", "mx.other.net", "mark it as intended", "https://app.example.com/monitors/m1"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("change alert missing %q:\n%s", want, m.Text)
		}
	}
	if strings.Contains(m.Text, "offline") {
		t.Error("a DNS change is not an outage")
	}
	c := chatContent(base, end)
	if c.Tone != toneWarning || !strings.Contains(c.Lines[0], "mail.example.com → mx.other.net") {
		t.Fatalf("%+v", c)
	}

	accepted := base
	accepted.Event, accepted.DNSStatus, accepted.DNSAcceptedBy, accepted.ResolvedAt = EventDNSChangeClosed, "accepted", "freddy@example.com", &end
	if m := Render(accepted); m.Subject != "HawkEye: the DNS change for example.com was accepted" || !strings.Contains(m.Text, "freddy@example.com marked") {
		t.Fatalf("%q\n%s", m.Subject, m.Text)
	}
	reverted := accepted
	reverted.DNSStatus, reverted.DNSAcceptedBy = "reverted", ""
	if m := Render(reverted); m.Subject != "HawkEye: the DNS record for example.com changed back" {
		t.Fatalf("%q", m.Subject)
	}
	if c := chatContent(reverted, end); c.Tone != toneGood || !strings.Contains(c.Lines[0], "changed back") {
		t.Fatalf("%+v", c)
	}

	p := buildWebhook(accepted, end)
	if p.DNSChange == nil || p.DNSChange.Status != "accepted" || p.DNSChange.ClosedAt == nil || p.DNSChange.After[0] != "mx.other.net" {
		t.Fatalf("%+v", p.DNSChange)
	}
	_, trig := pdBuild(t, base)
	_, res := pdBuild(t, accepted)
	if trig.Payload.Severity != "warning" || res.EventAction != "resolve" || res.DedupKey != trig.DedupKey {
		t.Fatalf("PagerDuty: %+v %+v", trig, res)
	}
}

func tcpAlert(event string) Alert {
	return Alert{Event: event, MonitorType: "tcp", MonitorID: "m1", MonitorName: "Orders database", MonitorURL: "db.example.com", Port: 5432,
		Cause: "Connection refused on port 5432", StartedAt: time.Date(2026, 11, 5, 8, 0, 0, 0, time.UTC), AppBaseURL: "https://app",
		From: "alerts@example.com", To: "me@example.com"}
}

func TestTCPOutageAlertNamesHostPort(t *testing.T) {
	now := time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC)
	a := tcpAlert(EventOutage)
	const target, title = "db.example.com:5432", "db.example.com:5432 is not accepting connections"
	if !a.IsTCP() || a.monitorType() != "tcp" || a.Target() != target {
		t.Fatalf("%v %q %q", a.IsTCP(), a.monitorType(), a.Target())
	}

	// A host and port are not a URL: no alert presents the target as a link or as a website.
	notURL := func(channel, s string) {
		t.Helper()
		for _, bad := range []string{"http://db.example", "https://db.example", "//db.example", "](db.example", "Website", "offline", "back online"} {
			if strings.Contains(s, bad) {
				t.Errorf("%s: contains %q: %s", channel, bad, s)
			}
		}
	}

	m := Render(a)
	if m.Subject != "HawkEye alert: "+title {
		t.Fatalf("subject = %q", m.Subject)
	}
	for _, want := range []string{title + " (Connection refused on port 5432)", "Service", target, "Orders database", "https://app/monitors/m1", "2026-11-05 08:00 UTC"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("email misses %q:\n%s", want, m.Text)
		}
	}
	notURL("email text", m.Text)
	notURL("email html", strings.ReplaceAll(m.HTML, "https://app/", ""))

	p := buildWebhook(a, now)
	if p.Monitor.Type != "tcp" || p.Monitor.URL != "db.example.com" || p.Monitor.Port != 5432 || p.Incident == nil {
		t.Fatalf("webhook: %+v", p.Monitor)
	}

	for _, channel := range []string{ChannelSlack, ChannelDiscord, ChannelTeams, ChannelTelegram} {
		_, body, _, err := buildRequest(channel, "https://example.test/hook?chat_id=1", a, "", "d", now)
		if err != nil {
			t.Fatal(err)
		}
		s := string(body)
		if !strings.Contains(s, "db.example.com:5432 is not accepting connections") && !strings.Contains(s, `db.example.com\\:5432`) {
			t.Errorf("%s misses the target: %s", channel, s)
		}
		if !strings.Contains(s, "Connection refused on port 5432") || !strings.Contains(s, "Orders database") {
			t.Errorf("%s misses the summary or name: %s", channel, s)
		}
		notURL(channel, strings.ReplaceAll(s, "https://app/", ""))
	}

	c := chatContent(a, now)
	if c.Title != "🔴 "+title || c.Target != "" || c.Tone != toneBad || c.Lines[0] != "Monitor: Orders database" || c.Lines[len(c.Lines)-1] != "Connection refused on port 5432" {
		t.Fatalf("chat: %+v", c)
	}

	_, body, _, err := buildRequest(ChannelPagerDuty, "https://events.pagerduty.com/v2/enqueue?routing_key=0123456789abcdef0123456789abcdef", a, "", "d", now)
	if err != nil {
		t.Fatal(err)
	}
	var ev struct {
		Payload struct {
			Summary, Source string
			Details         map[string]any `json:"custom_details"`
		}
	}
	mustUnmarshal(t, body, &ev)
	if ev.Payload.Source != "db.example.com" || ev.Payload.Details["monitored"] != target || !strings.Contains(ev.Payload.Summary, title) {
		t.Fatalf("pagerduty: %s", body)
	}
}

func TestTCPRecoveryAlert(t *testing.T) {
	now := time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC)
	end := tcpAlert(EventRecovery).StartedAt.Add(90 * time.Minute)
	a := tcpAlert(EventRecovery)
	a.ResolvedAt = &end

	m := Render(a)
	if m.Subject != "HawkEye recovery: db.example.com:5432 is accepting connections again" || !strings.Contains(m.Text, "1h 30m") ||
		!strings.Contains(m.Text, "db.example.com:5432 is accepting connections again") || strings.Contains(m.Text, "Website") || strings.Contains(m.Text, "online") {
		t.Fatalf("email: %q\n%s", m.Subject, m.Text)
	}
	c := chatContent(a, now)
	if c.Title != "✅ db.example.com:5432 is accepting connections again" || c.Tone != toneGood || c.Target != "" ||
		strings.Join(c.Lines, "|") != "Monitor: Orders database|Not accepting connections for 1h 30m" {
		t.Fatalf("chat: %+v", c)
	}
	for _, channel := range []string{ChannelSlack, ChannelDiscord, ChannelTeams, ChannelTelegram} {
		_, body, _, err := buildRequest(channel, "https://example.test/hook?chat_id=1", a, "", "d", now)
		if err != nil || !strings.Contains(string(body), "accepting connections again") || strings.Contains(string(body), "back online") {
			t.Errorf("%s: %v %s", channel, err, body)
		}
	}
	if p := buildWebhook(a, now); p.Monitor.Type != "tcp" || p.Monitor.Port != 5432 || p.Incident == nil || p.Incident.ResolvedAt == nil {
		t.Fatalf("webhook: %+v", p)
	}
}

// Discord turns a bare host name into a link; the host and port of a TCP monitor must not become one, so a TCP alert's target is escaped like any text.
func TestTCPFlapAlertNamesHostPortWithoutALink(t *testing.T) {
	since := time.Date(2026, 11, 5, 8, 0, 0, 0, time.UTC)
	a := tcpAlert(EventFlapping)
	a.FlappingSince, a.FlapOutages, a.FlapStatus = &since, 4, "open"
	if m := Render(a); !strings.Contains(m.Text, "Service") || !strings.Contains(m.Text, "db.example.com:5432") {
		t.Fatalf("email: %s", m.Text)
	}
	_, body, _, err := buildRequest(ChannelDiscord, "https://discord.com/api/webhooks/1/x", a, "", "d", since)
	if err != nil || strings.Contains(string(body), `"description":"db.example.com:5432`) || !strings.Contains(string(body), `db.example.com\\:5432`) {
		t.Fatalf("%v %s", err, body)
	}
}

func TestRenderSlowerThanUsualAlerts(t *testing.T) {
	start := time.Date(2026, 11, 2, 9, 15, 0, 0, time.UTC)
	end := start.Add(25 * time.Minute)
	base := Alert{MonitorID: "m1", MonitorName: "Shop", MonitorURL: "https://shop.example.com", StartedAt: start, SlowThresholdMs: 630, SlowPeakMs: 2400,
		SlowKind: "usual", SlowUsualP50Ms: 180, SlowUsualP90Ms: 420, AppBaseURL: "https://app.example.com", To: "me@example.com", From: "alerts@example.com"}

	slow := base
	slow.Event = EventSlow
	m := Render(slow)
	if m.Subject != "HawkEye alert: Shop is slower than usual" {
		t.Fatalf("%q", m.Subject)
	}
	for _, want := range []string{"Shop is slower than usual", "stayed above 630 ms for several checks in a row",
		"At this time of day they usually take 180 to 420 ms.", "2,400 ms", "Usual at this hour", "Alert limit"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("slow alert missing %q:\n%s", want, m.Text)
		}
	}
	if strings.Contains(strings.ToLower(m.Text), "threshold") {
		t.Errorf("a usual slowdown has no threshold of the customer's:\n%s", m.Text)
	}

	back := base
	back.Event, back.ResolvedAt, back.SlowEndedReason = EventSlowRecovery, &end, "recovered"
	m = Render(back)
	// Sent later, at another hour: the range is the one when it started. And recovering means under the limit, not within p50 to p90.
	if strings.Contains(m.Text, "Usual at this hour") || !strings.Contains(m.Text, "Usual when it started") || strings.Contains(m.Text, "within its usual") {
		t.Errorf("recovery copy:\n%s", m.Text)
	}
	if m.Subject != "HawkEye: Shop is back to its usual speed" || !strings.Contains(m.Text, "back within what's usual for it") ||
		!strings.Contains(m.Text, "25m") {
		t.Fatalf("%q\n%s", m.Subject, m.Text)
	}

	week := back
	week.SlowEndedReason, week.SlowNewP50Ms, week.SlowNewP90Ms = "new_normal", 1800, 2600
	m = Render(week)
	if m.Subject != "HawkEye: Shop has been slower for a week" || !strings.Contains(m.Text,
		"Shop has been slower than usual for a week, so HawkEye now treats 1,800 to 2,600 ms as usual and has closed this alert.") {
		t.Fatalf("%q\n%s", m.Subject, m.Text)
	}
	if strings.Contains(m.Text, "Usual at this hour") {
		t.Errorf("new normal copy:\n%s", m.Text)
	}
	week.SlowNewP50Ms, week.SlowNewP90Ms = 0, 0
	if m = Render(week); !strings.Contains(m.Text, "now treats its current response times as usual") {
		t.Fatalf("without a range:\n%s", m.Text)
	}
}
