package incidents

import (
	"context"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/net/publicsuffix"

	"hawkeye/internal/checks"
	"hawkeye/internal/results"
)

// Cause keys say what an outage might share with the organization's other outages (docs/plan-shared-cause-grouping.md). They are worked out once,
// when the outage is confirmed, from facts already in its failure snapshot: nothing new is collected from the monitored site.
//
//	ip:203.0.113.7             the server it connected to (or, for a failed DNS lookup, the one that last answered)
//	net:203.0.113.0/24         that server's network: /24 for IPv4, /48 for IPv6
//	domain:example.com         the registrable domain of the monitored address
//	provider:cloudflare        the CDN or host its response headers name
//	provider:cloudflare:502    and how that provider answered: a status code, or no-answer
//	fail:dns                   how it failed, for failures that point at shared infrastructure (dns, connect, tls, timeout)
//
// A monitor served by a recognized provider gets no ip: or net: keys: a provider's addresses are shared by its customers, so two sites on one
// Cloudflare address have nothing else in common.

// CauseInput is what CauseKeys reads about one outage.
type CauseInput struct {
	Kind     string                // the monitor's kind: http, tcp, dns, workflow or heartbeat
	URL      string                // the monitored address (a workflow's failing step's), or a DNS or TCP monitor's host name
	Category string                // the confirming check's error category
	Facts    *checks.ResponseFacts // what the confirming check saw (nil without a snapshot)
	LastGood *checks.ResponseFacts // what the same location saw when it last worked (nil when unknown)
}

// provider is a CDN or host recognized from response headers.
type provider struct {
	key   string
	match func(name, value string) bool // one header, name canonical, value as kept by the snapshot
}

func header(want string) func(string, string) bool {
	return func(name, _ string) bool { return name == want }
}

func headerHas(want, part string) func(string, string) bool {
	part = strings.ToLower(part)
	return func(name, value string) bool { return name == want && strings.Contains(strings.ToLower(value), part) }
}

func headerStarts(want, prefix string) func(string, string) bool {
	prefix = strings.ToLower(prefix)
	return func(name, value string) bool {
		return name == want && strings.HasPrefix(strings.ToLower(value), prefix)
	}
}

func anyOf(fs ...func(string, string) bool) func(string, string) bool {
	return func(name, value string) bool {
		return slices.ContainsFunc(fs, func(f func(string, string) bool) bool { return f(name, value) })
	}
}

// providers is checked in order. Only headers on the snapshot allowlist (checks.snapshotHeaders) can match.
var providers = []provider{
	{"cloudflare", anyOf(header("Cf-Ray"), headerStarts("Server", "cloudflare"))},
	{"cloudfront", anyOf(header("X-Amz-Cf-Pop"), headerHas("Via", "cloudfront"))},
	{"fastly", headerStarts("X-Served-By", "cache-")},
	{"vercel", anyOf(header("X-Vercel-Id"), headerStarts("Server", "vercel"))},
	{"netlify", anyOf(header("X-Nf-Request-Id"), headerStarts("Server", "netlify"))},
	{"fly", anyOf(header("Fly-Request-Id"), headerStarts("Server", "fly/"))},
	{"heroku", headerHas("Via", "vegur")},
	{"github-pages", headerStarts("Server", "github.com")},
	{"akamai", headerStarts("Server", "akamaighost")},
	{"render", header("Rndr-Id")},
}

// providerOf is the provider a response's headers name, or "".
func providerOf(f *checks.ResponseFacts) string {
	if f == nil {
		return ""
	}
	for _, p := range providers {
		for _, h := range f.Headers {
			if p.match(h.Name, h.Value) {
				return p.key
			}
		}
	}
	return ""
}

// sharedFailures are the error categories that point at infrastructure several monitors can share. An HTTP error or a failed assertion is each
// app's own answer.
var sharedFailures = []string{checks.CatDNS, checks.CatConnect, checks.CatTLS, checks.CatTimeout}

// maxKeyLen matches the column's limit.
const maxKeyLen = 300

// CauseKeys returns an outage's cause keys, sorted. Heartbeats have none: a missed ping says nothing about a server.
func CauseKeys(in CauseInput) []string {
	if in.Kind == "heartbeat" {
		return nil
	}
	var keys []string
	add := func(k string) {
		if len(k) <= maxKeyLen && !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	if d := RegistrableDomain(in.URL); d != "" {
		add("domain:" + d)
	}
	if slices.Contains(sharedFailures, in.Category) {
		add("fail:" + in.Category)
	}

	// The failing response's headers say who answered; with no response, the last good one says who usually does.
	prov := providerOf(in.Facts)
	answered := prov != "" && in.Facts.StatusCode != 0
	if prov == "" {
		prov = providerOf(in.LastGood)
	}
	if prov != "" {
		add("provider:" + prov)
		switch {
		case answered:
			add("provider:" + prov + ":" + strconv.Itoa(in.Facts.StatusCode))
		case in.Facts == nil || in.Facts.StatusCode == 0:
			add("provider:" + prov + ":no-answer")
		}
	} else {
		addr := ""
		if in.Facts != nil {
			addr = in.Facts.ServerAddr
		}
		if addr == "" && in.LastGood != nil {
			addr = in.LastGood.ServerAddr
		}
		if ip, ok := parseAddr(addr); ok {
			add("ip:" + ip.String())
			bits := 24
			if ip.Is6() {
				bits = 48
			}
			if p, err := ip.Prefix(bits); err == nil {
				add("net:" + p.String())
			}
		}
	}
	slices.Sort(keys)
	return keys
}

// RegistrableDomain is the registrable domain (such as example.co.uk) of a URL or bare host name, or "" for an address or something unreadable.
func RegistrableDomain(raw string) string {
	host := hostOf(raw)
	if host == "" {
		return ""
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return ""
	}
	d, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		return ""
	}
	return d
}

// hostOf is the lowercased host of a URL, or of a bare host name (DNS and TCP monitors), without a port.
func hostOf(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "//" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || strings.ContainsAny(u.Hostname(), " ") {
		return ""
	}
	return strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
}

// parseAddr reads an address with or without a port.
func parseAddr(s string) (netip.Addr, bool) {
	if s == "" {
		return netip.Addr{}, false
	}
	if ip, err := netip.ParseAddr(s); err == nil {
		return ip.Unmap(), true
	}
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return ap.Addr().Unmap(), true
	}
	return netip.Addr{}, false
}

// saveCauseKeys stores an outage's cause keys, in the transaction that opens its incident. A workflow's keys come from its failing step's address.
func saveCauseKeys(ctx context.Context, tx pgx.Tx, orgID, incidentID, monitorID uuid.UUID, startedAt time.Time, o results.Outage) error {
	r := o.Result
	step := -1
	if len(r.Steps) > 0 {
		step = r.FailedStep
	}
	var in CauseInput
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT m.kind, COALESCE((SELECT url FROM monitor_steps WHERE monitor_id = m.id AND position = $3), m.url),
			(SELECT facts FROM monitor_last_good WHERE monitor_id = m.id AND region = $2)
		FROM monitors m WHERE m.id = $1`, monitorID, o.Region, step).Scan(&in.Kind, &in.URL, &raw); err != nil {
		return err
	}
	in.Category, in.Facts, in.LastGood = r.ErrorCategory, r.Facts, results.LastGoodFor(raw, step)
	keys := CauseKeys(in)
	if len(keys) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO incident_cause_keys (incident_id, organization_id, started_at, key) SELECT $1, $2, $3, unnest($4::text[])`,
		incidentID, orgID, startedAt, keys)
	return err
}
