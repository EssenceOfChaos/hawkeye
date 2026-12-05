package notifications

import (
	"strings"
	"testing"
	"time"
)

func TestRelatedLine(t *testing.T) {
	cases := []struct {
		r    RelatedOutages
		want string
	}{
		{RelatedOutages{Key: "ip:203.0.113.7", Names: []string{"Blog"}, Total: 1}, "Also offline on the same server (203.0.113.7): Blog."},
		{RelatedOutages{Key: "ip:203.0.113.7", Names: []string{"Blog", "Shop"}, Total: 2}, "Also offline on the same server (203.0.113.7): Blog and Shop."},
		{RelatedOutages{Key: "ip:203.0.113.7", Names: []string{"A", "B", "C"}, Total: 3}, "Also offline on the same server (203.0.113.7): A, B and C."},
		{RelatedOutages{Key: "ip:203.0.113.7", Names: []string{"A", "B", "C", "D", "E"}, Total: 8}, "Also offline on the same server (203.0.113.7): A, B, C, D, E and 3 more."},
		{RelatedOutages{Key: "net:203.0.113.0/24", Names: []string{"Blog"}, Total: 1}, "Also offline on the same network (203.0.113.0/24): Blog."},
		{RelatedOutages{Key: "domain:example.com", Names: []string{"API"}, Total: 1}, "Also offline on example.com: API."},
		{RelatedOutages{Key: "provider:cloudflare:502", Names: []string{"Blog"}, Total: 1}, "Cloudflare is also answering 502 for Blog."},
		{RelatedOutages{Key: "provider:fastly:no-answer", Names: []string{"Blog"}, Total: 1}, "Fastly is also not answering for Blog."},
		{RelatedOutages{Key: "provider:vercel", Names: []string{"Blog"}, Total: 1}, "Also offline and served by Vercel: Blog."},
		{RelatedOutages{Key: "fail:dns", Names: []string{"Blog"}, Total: 1}, "Also failing their DNS lookups: Blog."},
	}
	for _, c := range cases {
		if got := c.r.Line(); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.r.Key, got, c.want)
		}
	}
}

func TestTheRelatedLineIsOnSingleOutagesOnly(t *testing.T) {
	a := Alert{Event: EventOutage, MonitorName: "Shop", MonitorURL: "https://shop.example.com", StartedAt: time.Now(), AppBaseURL: "https://app.example.com",
		Related: &RelatedOutages{Key: "ip:203.0.113.7", Names: []string{"Blog"}, Total: 1}}
	line := "Also offline on the same server (203.0.113.7): Blog."
	if m := Render(a); !strings.Contains(m.Text, line) {
		t.Fatalf("email:\n%s", m.Text)
	}
	if c := chatContent(a, time.Now()); !strings.Contains(strings.Join(c.Lines, "\n"), line) {
		t.Fatalf("chat %q", c.Lines)
	}
	for _, kind := range []string{"dns", "tcp"} {
		b := a
		b.MonitorType = kind
		if m := Render(b); !strings.Contains(m.Text, line) {
			t.Errorf("%s email:\n%s", kind, m.Text)
		}
	}
	rec := a
	rec.Event = EventRecovery
	if m := Render(rec); strings.Contains(m.Text, "Also offline") {
		t.Fatalf("a recovery says what else is offline:\n%s", m.Text)
	}
}
