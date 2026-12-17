package notifications

import (
	"net"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/time/rate"

	"hawkeye/internal/validation"
)

// ntfy (https://ntfy.sh): alerts are posted to a topic on ntfy.sh or on the customer's own ntfy server, and anyone subscribed to it in the ntfy app
// gets a push notification. The customer enters the topic (a name, which means ntfy.sh, or a full topic URL) and, optionally, an access token.
// The stored destination is the sealed topic URL with the token in its query, moved into an Authorization header when sending.
//
// On a public server the topic name is a password: anyone who knows it can read the alerts. So the label shown afterwards names only the server
// and the topic's last four characters, and errors never contain the URL.
//
// ntfy.sh limits each anonymous publisher by IP address (and a user without a paid ntfy tier too: it shares its IP's count). Every HawkEye alert
// leaves from the same server, so anonymous sends to ntfy.sh are paced here (ntfyPace), below ntfy.sh's refill rate, rather than sent into a 429.
// The plan is docs/plan-ntfy.md.

const (
	ntfyPublicHost = "ntfy.sh"
	ntfyTokenParam = "token"
	// ntfyMaxMessage keeps the message under ntfy's 4,096-byte limit with room for the rest of the JSON request.
	ntfyMaxMessage = 3500
	ntfyMaxTitle   = 250
)

var (
	ntfyTopic = regexp.MustCompile(`^[-_A-Za-z0-9]{1,64}$`)
	ntfyToken = regexp.MustCompile(`^tk_[A-Za-z0-9]{29}$`)
)

// NtfyURL validates a topic (a bare name means ntfy.sh, or https://<server>/<topic>) and an optional access token, and returns the URL to store
// with a label that names only the server and the topic's last characters.
func NtfyURL(topic, token string) (*url.URL, string, error) {
	topic, token = strings.TrimSpace(topic), strings.TrimSpace(token)
	bad := func(field, msg string) (*url.URL, string, error) { return nil, "", validation.New(field, msg) }
	if topic == "" {
		return bad("destination", "is required")
	}
	if len(topic) > maxURLLength {
		return bad("destination", "is too long")
	}
	host, name := ntfyPublicHost, topic
	if strings.Contains(topic, "/") || strings.Contains(topic, ":") {
		u, err := url.Parse(topic)
		if err != nil || u.Hostname() == "" {
			return bad("destination", "must be a topic name, or a topic URL such as https://ntfy.sh/my-alerts")
		}
		switch {
		case u.Scheme != "https":
			return bad("destination", "must start with https://")
		case u.User != nil:
			return bad("destination", "must not include sign-in details; use an access token instead")
		case u.Port() != "" && u.Port() != "443":
			return bad("destination", "must use port 443")
		case net.ParseIP(u.Hostname()) != nil:
			return bad("destination", "must use a host name, not an IP address")
		case u.RawQuery != "" || u.Fragment != "":
			return bad("destination", "must be just the server and the topic, such as https://ntfy.sh/my-alerts")
		}
		host, name = strings.ToLower(u.Hostname()), strings.Trim(u.Path, "/")
		if strings.Contains(name, "/") {
			return bad("destination", "must be the server followed by one topic name, such as https://ntfy.sh/my-alerts")
		}
	}
	switch {
	case !ntfyTopic.MatchString(name):
		return bad("destination", "topic names use only letters, digits, - and _, up to 64 characters")
	case strings.HasPrefix(name, "up"):
		// ntfy treats topics starting with "up" as UnifiedPush topics, limited by subscriber; it refuses them for alerts like these.
		return bad("destination", "topic names starting with \"up\" are reserved by ntfy for UnifiedPush; choose another name")
	case token != "" && !ntfyToken.MatchString(token):
		return bad("token", "must be an ntfy access token (tk_ followed by 29 letters and digits)")
	}
	u := &url.URL{Scheme: "https", Host: host, Path: "/" + name}
	if token != "" {
		u.RawQuery = url.Values{ntfyTokenParam: {token}}.Encode()
	}
	return u, ntfyLabel(host, name, token != ""), nil
}

func ntfyLabel(host, topic string, token bool) string {
	label := host + " topic"
	if len(topic) >= 8 {
		label += " ending " + topic[len(topic)-4:]
	}
	if token {
		label += ", with a token"
	}
	return label
}

// ntfyIdentity is what makes two ntfy destinations the same: the server and the topic, whatever the token.
func ntfyIdentity(u *url.URL) string { return strings.ToLower(u.Host) + u.Path }

// ntfyTarget splits a stored topic URL into where to post (the server's root, where ntfy takes JSON messages), the topic and the token.
func ntfyTarget(stored string) (root, topic, token string, err error) {
	u, err := url.Parse(stored)
	if err != nil {
		return "", "", "", err
	}
	token = u.Query().Get(ntfyTokenParam)
	topic = strings.Trim(u.Path, "/")
	return (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/"}).String(), topic, token, nil
}

// ntfyPriority is the alert's ntfy priority: 5 urgent, 4 high, 3 default, 2 low.
func ntfyPriority(a Alert) int {
	switch a.Event {
	case EventOutage, EventFlapping:
		return 5
	case EventDNSChange, EventLocationOffline:
		return 4
	case EventSSLExpiry:
		if a.SSLBucket == 0 {
			return 4
		}
	case EventDomainExpiry:
		if a.DomainBucket == 0 {
			return 4
		}
	case EventRecovery, EventSlowRecovery, EventFlappingEnded, EventDNSChangeClosed, EventLocationOnline:
		return 2
	}
	return 3
}

// ntfyMessage renders an alert as an ntfy JSON message: plain text (most ntfy apps don't render markdown), a priority by event, and a button
// back to HawkEye. The title keeps the emoji the other chat channels show.
func ntfyMessage(topic string, a Alert, m chatMessage) map[string]any {
	return map[string]any{
		"topic":    topic,
		"title":    truncateRunes(m.Title, ntfyMaxTitle),
		"message":  fitLines(m.details(func(s string) string { return s }), ntfyMaxMessage),
		"priority": ntfyPriority(a),
		"click":    m.Link,
		"actions":  []any{map[string]any{"action": "view", "label": "Open in HawkEye", "url": m.Link, "clear": true}},
	}
}

// fitLines joins lines with newlines, dropping whole lines from the end (and saying so) to stay within max bytes.
func fitLines(lines []string, max int) string {
	out := strings.Join(lines, "\n")
	if len(out) <= max {
		return out
	}
	const more = "\n…"
	for n := len(lines) - 1; n > 0; n-- {
		if s := strings.Join(lines[:n], "\n"); len(s)+len(more) <= max {
			return s + more
		}
	}
	// One line longer than the limit: cut it at a character boundary.
	s := lines[0][:max-len(more)]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s + more
}

// ntfyKind names a stored destination's server ("ntfy.sh" or "self_hosted") and whether it sends a token ("token" or "none"), for the metric and
// for pacing: anonymous posts to ntfy.sh share HawkEye's per-IP allowance there.
func ntfyKind(stored string) (server, auth string) {
	server, auth = "self_hosted", "none"
	u, err := url.Parse(stored)
	if err != nil {
		return server, auth
	}
	if strings.EqualFold(u.Hostname(), ntfyPublicHost) {
		server = ntfyPublicHost
	}
	if u.Query().Get(ntfyTokenParam) != "" {
		auth = "token"
	}
	return server, auth
}

// ntfyPacer keeps anonymous posts to ntfy.sh under its per-IP limit (a burst of 60, then one every 5 to 10 seconds). HawkEye stays below it, so
// alerts wait a few seconds in our queue instead of being refused. Only the primary's dispatcher sends alerts, so one process-wide bucket is enough.
type ntfyPacer struct {
	mu  sync.Mutex
	lim *rate.Limiter
}

func newNtfyPacer() *ntfyPacer {
	return &ntfyPacer{lim: rate.NewLimiter(rate.Every(12*time.Second), 40)}
}

// wait takes a turn and returns 0, or returns how long until the next turn without taking one. A low-priority alert (a recovery) waits a little
// longer than that, so outages queued behind the same wait go first.
func (p *ntfyPacer) wait(now time.Time, priority int) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	r := p.lim.ReserveN(now, 1)
	d := r.DelayFrom(now)
	if d == 0 {
		return 0
	}
	r.CancelAt(now)
	if priority < 3 {
		d += 10 * time.Second
	}
	return max(d, time.Second)
}
