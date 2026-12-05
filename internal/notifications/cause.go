package notifications

import (
	"slices"
	"strconv"
	"strings"
)

// What a group of outages shares, from their incidents' cause keys (incident_cause_keys, docs/plan-shared-cause-grouping.md). It changes what a
// grouped message says, never when or whether it is sent.

// SharedCause is the cause key that best explains a group of alerts.
type SharedCause struct {
	Key     string // such as "ip:203.0.113.7"
	Kind    string // causeServer, causeNetwork, …
	Covered int    // how many of the alerts have the key
	Of      int    // how many alerts there are
}

// The kinds of cause key, strongest first: a provider's answer also says where the fault is, and a shared server is a stronger sign than a shared
// domain, network, provider or way of failing. Also the values of hawkeye_notification_groups_total's cause label, with causeNone.
const (
	causeProviderAnswer = "provider_answer"
	causeServer         = "server"
	causeDomain         = "domain"
	causeNetwork        = "network"
	causeProvider       = "provider"
	causeFailure        = "failure"
	causeNone           = "none"
)

var causeStrength = []string{causeProviderAnswer, causeServer, causeDomain, causeNetwork, causeProvider, causeFailure}

func causeKind(key string) string {
	prefix, rest, _ := strings.Cut(key, ":")
	switch prefix {
	case "ip":
		return causeServer
	case "net":
		return causeNetwork
	case "domain":
		return causeDomain
	case "fail":
		return causeFailure
	case "provider":
		if strings.Contains(rest, ":") {
			return causeProviderAnswer
		}
		return causeProvider
	}
	return ""
}

// covers reports whether a key shared by covered of n alerts explains the group: all of them, or at least 3 and at least four fifths.
func covers(covered, n int) bool { return covered == n || covered >= 3 && covered*5 >= n*4 }

// sharedCause is the strongest cause key that covers the alerts, or nil when none does (or there are fewer than two).
func sharedCause(alerts []Alert) *SharedCause {
	if len(alerts) < 2 {
		return nil
	}
	count := map[string]int{}
	for _, a := range alerts {
		for _, k := range slices.Compact(slices.Sorted(slices.Values(a.CauseKeys))) {
			count[k]++
		}
	}
	var best *SharedCause
	rank := func(s *SharedCause) int { return slices.Index(causeStrength, s.Kind) }
	for k, n := range count {
		s := &SharedCause{Key: k, Kind: causeKind(k), Covered: n, Of: len(alerts)}
		if s.Kind == "" || !covers(n, len(alerts)) {
			continue
		}
		if best == nil || rank(s) < rank(best) || rank(s) == rank(best) && (n > best.Covered || n == best.Covered && k < best.Key) {
			best = s
		}
	}
	return best
}

// providerNames are the providers' names as alerts show them (internal/incidents' provider table has the same keys).
var providerNames = map[string]string{
	"cloudflare": "Cloudflare", "cloudfront": "Amazon CloudFront", "fastly": "Fastly", "vercel": "Vercel", "netlify": "Netlify", "fly": "Fly.io",
	"heroku": "Heroku", "github-pages": "GitHub Pages", "akamai": "Akamai", "render": "Render",
}

// ProviderName is a provider key's name for people, such as "Amazon CloudFront" for cloudfront.
func ProviderName(key string) string {
	if n, ok := providerNames[key]; ok {
		return n
	}
	return key
}

// value is the part of the key after its kind: the address, network, domain, provider or failure.
func (s SharedCause) value() string {
	_, v, _ := strings.Cut(s.Key, ":")
	return v
}

// provider splits a provider key's value into the provider's name and, for an answer key, the answer.
func (s SharedCause) provider() (name, answer string) {
	key, answer, _ := strings.Cut(s.value(), ":")
	return ProviderName(key), answer
}

// Phrase is what the group shares, to follow the title: "all on the server at 203.0.113.7", or "18 on …" when not all of them do.
func (s SharedCause) Phrase() string {
	who := "all"
	if s.Covered < s.Of {
		who = strconv.Itoa(s.Covered)
	}
	switch s.Kind {
	case causeServer:
		return who + " on the server at " + s.value()
	case causeNetwork:
		return who + " on servers in " + s.value()
	case causeDomain:
		return who + " on " + s.value()
	case causeProvider, causeProviderAnswer:
		name, _ := s.provider()
		return who + " served by " + name
	case causeFailure:
		return who + " " + map[string]string{"dns": "failing their DNS lookups", "connect": "refusing or dropping connections",
			"tls": "failing the TLS handshake", "timeout": "timing out"}[s.value()]
	}
	return ""
}

// Sentence says what the shared cause suggests checking. It names what is shared and stops short of a diagnosis.
func (s SharedCause) Sentence() string {
	each, they := "each of them", "They are all"
	if s.Covered < s.Of {
		each, they = strconv.Itoa(s.Covered)+" of them", strconv.Itoa(s.Covered)+" of them are"
	}
	switch s.Kind {
	case causeServer:
		return they + " served from that address, so check that server first."
	case causeNetwork:
		return "They are on neighboring addresses, often one hosting provider's network."
	case causeDomain:
		return "Check the " + s.value() + " site, its DNS records and its certificate."
	case causeProvider:
		name, _ := s.provider()
		return "Check " + name + "'s status page."
	case causeProviderAnswer:
		name, answer := s.provider()
		if answer == "no-answer" {
			if s.Covered < s.Of {
				return name + " didn't answer for " + each + ". Check " + name + "'s status page."
			}
			return name + " didn't answer for any of them. Check " + name + "'s status page."
		}
		if code, err := strconv.Atoi(answer); err == nil && code >= 500 {
			return name + " answered " + answer + " for " + each + ", so " + name + " is up but isn't getting an answer from the servers behind it."
		}
		return name + " answered " + answer + " for " + each + "."
	case causeFailure:
		return map[string]string{"dns": "That often means one DNS provider.", "connect": "That often means one server or network.",
			"tls": "That often means one certificate, proxy or load balancer.", "timeout": "That often means one overloaded server or network."}[s.value()]
	}
	return ""
}

// elsewhere is what a grouped message says about a listed monitor that doesn't share the cause.
func (s SharedCause) elsewhere(a Alert) string {
	switch s.Kind {
	case causeServer:
		return "on another server"
	case causeNetwork:
		return "on another network"
	case causeDomain:
		return "on another domain"
	case causeProviderAnswer:
		name, _ := s.provider()
		prov, _, _ := strings.Cut(s.value(), ":")
		if slices.Contains(a.CauseKeys, "provider:"+prov) {
			return name + " answered differently"
		}
		return "not served by " + name
	case causeProvider:
		name, _ := s.provider()
		return "not served by " + name
	}
	return "failed differently"
}

// shares reports whether an alert has the cause's key.
func (s SharedCause) shares(a Alert) bool { return slices.Contains(a.CauseKeys, s.Key) }

// ordered is the group's alerts with those sharing the cause first, each group in its original order.
func ordered(alerts []Alert, s *SharedCause) []Alert {
	if s == nil || s.Covered == s.Of {
		return alerts
	}
	out := make([]Alert, 0, len(alerts))
	for _, a := range alerts {
		if s.shares(a) {
			out = append(out, a)
		}
	}
	for _, a := range alerts {
		if !s.shares(a) {
			out = append(out, a)
		}
	}
	return out
}

// GroupCause is the cause label for hawkeye_notification_groups_total: the kind of cause a grouped message named, or "none".
func GroupCause(a Alert) string {
	if s := groupCause(a); s != nil {
		return s.Kind
	}
	return causeNone
}

// groupCause is the shared cause a grouped alert names: outages, recoveries and flapping only.
func groupCause(a Alert) *SharedCause {
	switch a.Event {
	case EventOutage, EventRecovery, EventFlapping:
		return sharedCause(a.Group)
	}
	return nil
}

// CauseRank orders cause keys by strength, as grouped messages do: lower is stronger, -1 for a key of no known kind.
func CauseRank(key string) int { return slices.Index(causeStrength, causeKind(key)) }

// CauseKind is a cause key's kind: server, network, domain, provider_answer, provider or failure ("" when unknown).
func CauseKind(key string) string { return causeKind(key) }

// DescribeShared says what outages sharing a cause key have in common, as a heading for a list of them: "On the same server (203.0.113.7)".
func DescribeShared(key string) string {
	s := SharedCause{Key: key, Kind: causeKind(key)}
	switch s.Kind {
	case causeServer:
		return "On the same server (" + s.value() + ")"
	case causeNetwork:
		return "On the same network (" + s.value() + ")"
	case causeDomain:
		return "On " + s.value()
	case causeProviderAnswer:
		name, answer := s.provider()
		if answer == "no-answer" {
			return name + " didn't answer for these either"
		}
		return name + " answered " + answer + " for these too"
	case causeProvider:
		name, _ := s.provider()
		return "Also served by " + name
	case causeFailure:
		return map[string]string{"dns": "Also failing their DNS lookups", "connect": "Also refusing or dropping connections",
			"tls": "Also failing the TLS handshake", "timeout": "Also timing out"}[s.value()]
	}
	return key
}
