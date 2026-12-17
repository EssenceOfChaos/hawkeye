package notifications

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

const testNtfyToken = "tk_abcdefghijklmnopqrstuvwxyz012"

func TestNtfyURL(t *testing.T) {
	ok := []struct{ topic, token, url, label string }{
		{"hawkeye-alerts-7f3k", "", "https://ntfy.sh/hawkeye-alerts-7f3k", "ntfy.sh topic ending 7f3k"},
		{" https://ntfy.sh/hawkeye-alerts-7f3k/ ", "", "https://ntfy.sh/hawkeye-alerts-7f3k", "ntfy.sh topic ending 7f3k"},
		{"https://Ntfy.Example.com:443/ops", testNtfyToken, "https://ntfy.example.com/ops?token=" + testNtfyToken, "ntfy.example.com topic, with a token"},
		{"alerts_2026", testNtfyToken, "https://ntfy.sh/alerts_2026?token=" + testNtfyToken, "ntfy.sh topic ending 2026, with a token"},
	}
	for _, c := range ok {
		u, label, err := NtfyURL(c.topic, c.token)
		if err != nil || u.String() != c.url || label != c.label {
			t.Errorf("NtfyURL(%q, %q) = %v, %q, %v; want %s, %q", c.topic, c.token, u, label, err, c.url, c.label)
		}
	}
	bad := []struct{ topic, token, field, says string }{
		{"", "", "destination", "required"},
		{"http://ntfy.sh/alerts", "", "destination", "https://"},
		{"https://ntfy.sh:8080/alerts", "", "destination", "port 443"},
		{"https://1.2.3.4/alerts", "", "destination", "host name"},
		{"https://me:pw@ntfy.sh/alerts", "", "destination", "access token"},
		{"https://ntfy.sh/alerts?x=1", "", "destination", "just the server"},
		{"https://ntfy.sh/a/b", "", "destination", "one topic"},
		{"https://ntfy.sh/", "", "destination", "topic names"},
		{"ntfy.sh/alerts", "", "destination", "topic URL"},
		{"my alerts", "", "destination", "topic names"},
		{strings.Repeat("a", 65), "", "destination", "64"},
		{"upAlerts", "", "destination", "UnifiedPush"},
		{"alerts", "secret", "token", "tk_"},
	}
	for _, c := range bad {
		_, _, err := NtfyURL(c.topic, c.token)
		if err == nil || !strings.Contains(err.Error(), c.field) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("NtfyURL(%q, %q) error = %v; want %s: …%s…", c.topic, c.token, err, c.field, c.says)
		}
	}
}

func TestNtfyLabelNeverShowsTheWholeTopic(t *testing.T) {
	for _, topic := range []string{"a", "short", "hawkeye-alerts-secret"} {
		if _, label, _ := NtfyURL(topic, ""); strings.Contains(label, topic) {
			t.Errorf("label %q shows the topic %q", label, topic)
		}
	}
}

func TestNtfyPriorityByEvent(t *testing.T) {
	cases := []struct {
		a    Alert
		want int
	}{
		{Alert{Event: EventOutage}, 5},
		{Alert{Event: EventFlapping}, 5},
		{Alert{Event: EventDNSChange}, 4},
		{Alert{Event: EventSSLExpiry, SSLBucket: 7}, 3},
		{Alert{Event: EventSSLExpiry, SSLBucket: 0}, 4},
		{Alert{Event: EventDomainExpiry, DomainBucket: 30}, 3},
		{Alert{Event: EventDomainExpiry, DomainBucket: 0}, 4},
		{Alert{Event: EventSlow}, 3},
		{Alert{Event: EventTest}, 3},
		{Alert{Event: EventRecovery}, 2},
		{Alert{Event: EventSlowRecovery}, 2},
		{Alert{Event: EventFlappingEnded}, 2},
		{Alert{Event: EventDNSChangeClosed}, 2},
		{Alert{Event: EventLocationOffline}, 4},
		{Alert{Event: EventLocationOnline}, 2},
	}
	for _, c := range cases {
		if got := ntfyPriority(c.a); got != c.want {
			t.Errorf("%s (ssl %d, domain %d): priority %d, want %d", c.a.Event, c.a.SSLBucket, c.a.DomainBucket, got, c.want)
		}
	}
}

func TestNtfyRequestCarriesTheTokenOnlyInTheHeader(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	a := Alert{Event: EventOutage, MonitorID: "m1", MonitorName: "Shop", MonitorURL: "https://shop.example.com", StartedAt: now, Cause: "Received HTTP 503",
		AppBaseURL: "https://app.example.com"}
	to, body, h, err := buildRequest(ChannelNtfy, "https://ntfy.example.com/ops?token="+testNtfyToken, a, "", "d1", now)
	if err != nil {
		t.Fatal(err)
	}
	if to != "https://ntfy.example.com/" || h["Authorization"] != "Bearer "+testNtfyToken || strings.Contains(to+string(body), testNtfyToken) {
		t.Fatalf("to %s, headers %v, body %s", to, h, body)
	}
	var m struct {
		Topic, Title, Message, Click string
		Priority                     int
		Actions                      []map[string]any
	}
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}
	if m.Topic != "ops" || m.Title != "🔴 Shop may be offline" || m.Priority != 5 || !strings.Contains(m.Message, "https://shop.example.com") ||
		!strings.Contains(m.Message, "Received HTTP 503") || m.Click != "https://app.example.com/incidents" || len(m.Actions) != 1 ||
		m.Actions[0]["label"] != "Open in HawkEye" || m.Actions[0]["url"] != m.Click {
		t.Fatalf("%+v", m)
	}

	to, _, h, _ = buildRequest(ChannelNtfy, "https://ntfy.sh/alerts", a, "", "d1", now)
	if to != "https://ntfy.sh/" || h["Authorization"] != "" {
		t.Fatalf("no token: to %s, headers %v", to, h)
	}
}

func TestFitLinesStaysUnderTheLimit(t *testing.T) {
	lines := []string{"first line", strings.Repeat("x", 100), "last"}
	if got := fitLines(lines, 1000); got != strings.Join(lines, "\n") {
		t.Fatalf("short messages are unchanged: %q", got)
	}
	if got := fitLines(lines, 50); got != "first line\n…" {
		t.Fatalf("whole lines are dropped from the end: %q", got)
	}
	if got := fitLines([]string{strings.Repeat("é", 40)}, 21); len(got) > 21 || !strings.HasSuffix(got, "…") || !strings.HasPrefix(got, "éé") {
		t.Fatalf("one long line is cut at a character boundary: %q (%d bytes)", got, len(got))
	}
}

func TestNtfyPacerHoldsBackOnceTheBurstIsUsed(t *testing.T) {
	p := newNtfyPacer()
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	for i := range 40 {
		if w := p.wait(now, 5); w != 0 {
			t.Fatalf("send %d of the burst waited %v", i+1, w)
		}
	}
	urgent := p.wait(now, 5)
	if urgent <= 0 || urgent > 12*time.Second {
		t.Fatalf("after the burst an outage waits for the next turn, got %v", urgent)
	}
	if low := p.wait(now, 2); low <= urgent {
		t.Fatalf("a recovery waits longer than an outage: %v vs %v", low, urgent)
	}
	if w := p.wait(now.Add(12*time.Second), 5); w != 0 {
		t.Fatalf("a held-back alert didn't use up a turn, so the next one is free after the refill: waited %v", w)
	}
}

func TestRetryDelayHonorsALongerRetryAfter(t *testing.T) {
	var se statusError
	if d := retryDelay(time.Minute, statusError{code: 429, retryAfter: 10 * time.Minute}, &se); d != 10*time.Minute {
		t.Fatalf("a longer Retry-After wins: %v", d)
	}
	if d := retryDelay(time.Minute, statusError{code: 429, retryAfter: 5 * time.Second}, &se); d != time.Minute {
		t.Fatalf("a shorter Retry-After never shortens the backoff, so retries can't use up their attempts in seconds: %v", d)
	}
	if d := retryDelay(time.Minute, errors.New("timeout"), &se); d != time.Minute {
		t.Fatalf("other errors keep the backoff: %v", d)
	}
}
