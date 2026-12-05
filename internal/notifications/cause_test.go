package notifications

import (
	"strings"
	"testing"
)

// withKeys gives the group's members cause keys: keys[i] for member i.
func withKeys(g Alert, keys ...[]string) Alert {
	for i := range g.Group {
		if i < len(keys) {
			g.Group[i].CauseKeys = keys[i]
		}
	}
	return g
}

func repeat(n int, keys ...string) [][]string {
	out := make([][]string, n)
	for i := range out {
		out[i] = keys
	}
	return out
}

func TestSharedCauseNeedsEveryOutageOrThreeAndFourFifths(t *testing.T) {
	server := []string{"domain:a.com", "ip:203.0.113.7", "net:203.0.113.0/24"}
	other := []string{"domain:b.com", "ip:198.51.100.2", "net:198.51.100.0/24"}
	cases := []struct {
		name    string
		keys    [][]string
		want    string
		covered int
	}{
		{"two of two", repeat(2, server...), "ip:203.0.113.7", 2},
		{"one of two is not enough", [][]string{server, other}, "", 0},
		{"four of five", append(repeat(4, server...), other), "ip:203.0.113.7", 4},
		{"three of four is under four fifths", append(repeat(3, server...), other), "", 0},
		{"two of two with nothing in common", [][]string{{"fail:dns"}, {"fail:tls"}}, "", 0},
		{"no keys at all", [][]string{nil, nil, nil}, "", 0},
	}
	for _, c := range cases {
		g := withKeys(groupOf(len(c.keys), EventOutage), c.keys...)
		s := sharedCause(g.Group)
		switch {
		case c.want == "" && s != nil:
			t.Errorf("%s: got %+v, want none", c.name, *s)
		case c.want != "" && (s == nil || s.Key != c.want || s.Covered != c.covered || s.Of != len(c.keys)):
			t.Errorf("%s: got %+v, want %s covering %d", c.name, s, c.want, c.covered)
		}
	}
}

func TestSharedCausePrefersTheStrongestKey(t *testing.T) {
	cases := []struct {
		name string
		keys []string
		want string
	}{
		{"a provider's answer beats everything", []string{"domain:a.com", "fail:timeout", "provider:cloudflare", "provider:cloudflare:502"}, "provider:cloudflare:502"},
		{"a server beats its domain and network", []string{"domain:a.com", "ip:203.0.113.7", "net:203.0.113.0/24"}, "ip:203.0.113.7"},
		{"a domain beats a network", []string{"domain:a.com", "net:203.0.113.0/24"}, "domain:a.com"},
		{"a network beats a provider and a failure", []string{"fail:connect", "net:203.0.113.0/24", "provider:fly"}, "net:203.0.113.0/24"},
		{"a provider beats how it failed", []string{"fail:timeout", "provider:vercel"}, "provider:vercel"},
		{"how it failed is the last resort", []string{"fail:dns"}, "fail:dns"},
	}
	for _, c := range cases {
		s := sharedCause(withKeys(groupOf(3, EventOutage), repeat(3, c.keys...)...).Group)
		if s == nil || s.Key != c.want {
			t.Errorf("%s: got %+v, want %s", c.name, s, c.want)
		}
	}
	// A weaker key covering everyone loses to a stronger one that qualifies with less.
	keys := append(repeat(4, "domain:a.com", "ip:203.0.113.7"), []string{"domain:a.com", "ip:198.51.100.2"})
	if s := sharedCause(withKeys(groupOf(5, EventOutage), keys...).Group); s == nil || s.Key != "ip:203.0.113.7" || s.Covered != 4 {
		t.Fatalf("got %+v", s)
	}
}

func TestGroupedOutageNamesTheSharedServer(t *testing.T) {
	g := withKeys(groupOf(20, EventOutage), repeat(20, "domain:example.com", "ip:203.0.113.7", "net:203.0.113.0/24")...)
	m := Render(g)
	if m.Subject != "HawkEye alert: 20 monitors may be offline, all on the server at 203.0.113.7" {
		t.Fatalf("subject %q", m.Subject)
	}
	if !strings.Contains(m.Text, "They are all served from that address, so check that server first.") {
		t.Fatalf("email:\n%s", m.Text)
	}
	if strings.Contains(m.Text, "often share") {
		t.Fatalf("the old guess is still there:\n%s", m.Text)
	}
	c := chatContent(g, g.Group[0].StartedAt)
	if c.Title != "🔴 20 monitors may be offline, all on the server at 203.0.113.7" || !strings.HasPrefix(c.Lines[0], "They are all served from that address") {
		t.Fatalf("chat %q %q", c.Title, c.Lines[0])
	}
}

func TestGroupedOutageWithoutASharedCauseDoesNotGuess(t *testing.T) {
	m := Render(groupOf(3, EventOutage))
	if m.Subject != "HawkEye alert: 3 monitors may be offline" || strings.Contains(m.Text, "often share") {
		t.Fatalf("%q\n%s", m.Subject, m.Text)
	}
}

func TestSharedCauseWording(t *testing.T) {
	cases := []struct {
		keys            []string
		title, sentence string
	}{
		{[]string{"provider:cloudflare:502"}, "all served by Cloudflare",
			"Cloudflare answered 502 for each of them, so Cloudflare is up but isn't getting an answer from the servers behind it."},
		{[]string{"provider:cloudfront:no-answer"}, "all served by Amazon CloudFront",
			"Amazon CloudFront didn't answer for any of them. Check Amazon CloudFront's status page."},
		{[]string{"provider:github-pages:404"}, "all served by GitHub Pages", "GitHub Pages answered 404 for each of them."},
		{[]string{"provider:vercel"}, "all served by Vercel", "Check Vercel's status page."},
		{[]string{"net:203.0.113.0/24"}, "all on servers in 203.0.113.0/24", "They are on neighboring addresses, often one hosting provider's network."},
		{[]string{"domain:example.com"}, "all on example.com", "Check the example.com site, its DNS records and its certificate."},
		{[]string{"fail:dns"}, "all failing their DNS lookups", "That often means one DNS provider."},
		{[]string{"fail:connect"}, "all refusing or dropping connections", "That often means one server or network."},
		{[]string{"fail:tls"}, "all failing the TLS handshake", "That often means one certificate, proxy or load balancer."},
		{[]string{"fail:timeout"}, "all timing out", "That often means one overloaded server or network."},
	}
	for _, c := range cases {
		g := withKeys(groupOf(3, EventOutage), repeat(3, c.keys...)...)
		title, intro := groupWording(g)
		if !strings.HasSuffix(title, ", "+c.title) || !strings.HasPrefix(intro, c.sentence) {
			t.Errorf("%v:\n got %q / %q\nwant %q / %q", c.keys, title, intro, c.title, c.sentence)
		}
	}
}

func TestPartlySharedCauseSaysHowManyAndMarksTheOthers(t *testing.T) {
	keys := append(repeat(18, "ip:203.0.113.7"), []string{"ip:198.51.100.2"}, []string{"fail:dns"})
	g := withKeys(groupOf(20, EventOutage), keys...)
	// The two that don't share it come first in the alerts, to check they are listed after the others.
	g.Group[0], g.Group[18] = g.Group[18], g.Group[0]
	m := Render(g)
	if m.Subject != "HawkEye alert: 20 monitors may be offline, 18 on the server at 203.0.113.7" {
		t.Fatalf("subject %q", m.Subject)
	}
	if !strings.Contains(m.Text, "18 of them are served from that address") {
		t.Fatalf("email:\n%s", m.Text)
	}
	// In a group small enough to list in full, the one that doesn't share it is listed last, and marked.
	small := withKeys(groupOf(5, EventOutage), []string{"ip:198.51.100.2"}, []string{"ip:203.0.113.7"}, []string{"ip:203.0.113.7"},
		[]string{"ip:203.0.113.7"}, []string{"ip:203.0.113.7"})
	c := chatContent(small, small.Group[0].StartedAt)
	last := c.Lines[len(c.Lines)-1]
	if !strings.HasPrefix(last, "• Client 0: on another server") || !strings.HasPrefix(c.Lines[1], "• Client 1:") {
		t.Fatalf("the other one is listed last and marked: %q", c.Lines)
	}
	if e := Render(small); !strings.Contains(e.Text, "Client 0") || strings.Index(e.Text, "Client 0") < strings.Index(e.Text, "Client 4") {
		t.Fatalf("email lists it last too:\n%s", e.Text)
	}
}

func TestRecoveriesAndFlappingNameTheSharedCauseToo(t *testing.T) {
	for event, want := range map[string]string{
		EventRecovery: "HawkEye recovery: 2 monitors are back online, all on the server at 203.0.113.7",
		EventFlapping: "HawkEye alert: 2 monitors are flapping, all on the server at 203.0.113.7",
	} {
		g := withKeys(groupOf(2, event), repeat(2, "ip:203.0.113.7")...)
		if m := Render(g); m.Subject != want {
			t.Errorf("%s: %q", event, m.Subject)
		}
	}
}
