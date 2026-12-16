// Package domaincheck answers "when does this domain expire, and who is it registered with?" for the free domain expiry checker. It asks the
// domain's registry over RDAP (and WHOIS, for the expiry date, where RDAP has nothing), with the same clients and address rules as the daily
// expiry job in internal/domains.
//
// Only registration facts are returned: the registrar, the dates, the registry status codes, the name servers and DNSSEC. Contact details are
// never read out of a record (internal/domains keeps only the registrar's name), so the tool cannot be used to look people up.
//
// The registries are shared with HawkEye's own customers: the API and the worker run on the same server, so a registry that rate-limits this
// tool's address would also delay customers' expiry warnings. On top of the shared limits of internal/toolguard (a cache, a cap on lookups at
// once and a budget per domain), each top-level domain gets a budget of fresh lookups per minute, whoever asks.
package domaincheck

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"hawkeye/internal/domains"
	"hawkeye/internal/publichost"
	"hawkeye/internal/toolguard"
)

// Errors a visitor is told about. *domains.UnavailableError is returned as it is (its reason is written for people).
var (
	// ErrNotRegistered means the registry has no record of the domain.
	ErrNotRegistered = errors.New("domain not registered")
	// ErrUnreachable means the registry did not answer (a timeout, an outage or a rate limit); trying later may work.
	ErrUnreachable = errors.New("registry unreachable")
	// ErrRegistryBusy means this top-level domain's registry has been asked as often as this tool allows in the last minute.
	ErrRegistryBusy = errors.New("registry budget used up")
)

var ErrBusy = toolguard.ErrBusy

type TargetLimitedError = toolguard.TargetLimitedError
type InvalidHostError = publichost.InvalidHostError
type UnavailableError = domains.UnavailableError

const (
	// Registration data changes rarely; a visitor who has just renewed may need to wait this long to see it.
	cacheTTL     = 10 * time.Minute
	totalTimeout = 25 * time.Second // an RDAP query (20 s client timeout) and a short WHOIS fallback
	concurrency  = 4
	// RegistryBudget is how many fresh lookups one top-level domain's registry gets from this tool per minute.
	RegistryBudget = 20
	registrySpan   = time.Minute
	maxTLDs        = 5000
)

// Report is what the registry publishes about one registered domain.
type Report struct {
	Domain string `json:"domain"`
	// Host is what the visitor asked about when that was a name under the domain (www.example.com for example.com).
	Host      string    `json:"host,omitempty"`
	CheckedAt time.Time `json:"checked_at"`
	Source    string    `json:"source"` // rdap or whois
	// Status is valid, expiring (30 days or fewer left), expired, or unknown when the registry publishes no expiry date.
	Status        string     `json:"status"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	DaysRemaining *int       `json:"days_remaining,omitempty"`
	CreatedAt     *time.Time `json:"created_at,omitempty"`
	UpdatedAt     *time.Time `json:"updated_at,omitempty"`
	Registrar     string     `json:"registrar,omitempty"`
	// RegistryStatus holds the status codes as RDAP writes them ("client transfer prohibited"); empty from WHOIS.
	RegistryStatus []string `json:"registry_status"`
	Nameservers    []string `json:"nameservers"`
	DNSSEC         *bool    `json:"dnssec,omitempty"`
}

// StatusUnknown is a registration whose registry publishes no expiry date.
const StatusUnknown = "unknown"

// Registry reads a registration over RDAP. *domains.RDAP is the production one.
type Registry interface {
	Registration(ctx context.Context, name string) (domains.Registration, error)
}

type Service struct {
	rdap  Registry
	whois domains.Looker // nil: no fallback
	now   func() time.Time
	guard *toolguard.Guard[Report]

	mu     sync.Mutex
	perTLD map[string][]time.Time
}

// New builds a Service that asks rdap, and whois for the expiry date where RDAP has nothing (nil turns that off).
func New(rdap Registry, whois domains.Looker) *Service {
	return &Service{rdap: rdap, whois: whois, now: time.Now, perTLD: map[string][]time.Time{},
		guard: toolguard.New[Report](toolguard.Options{Timeout: totalTimeout, CacheTTL: cacheTTL, Concurrency: concurrency})}
}

// Inspect looks up the registration of the domain a visitor typed (a domain, a name under it, or a URL). Errors are ErrNotRegistered,
// ErrUnreachable, ErrRegistryBusy, *UnavailableError, ErrBusy, *TargetLimitedError, *InvalidHostError, or the context's error.
func (s *Service) Inspect(ctx context.Context, input string) (Report, error) {
	t, err := publichost.Parse(input)
	if err != nil {
		return Report{}, err
	}
	name, ok := domains.Registrable(t.Host)
	if !ok {
		return Report{}, &InvalidHostError{Reason: "That name is not registered on its own: it belongs to its provider's domain (as sites on github.io belong to github.io). Enter a domain such as example.com."}
	}
	r, err := s.guard.Do(ctx, name, func(ctx context.Context) (Report, error) { return s.run(ctx, name) })
	if err != nil {
		return Report{}, err
	}
	if t.Host != name {
		r.Host = t.Host
	}
	return r, nil
}

func (s *Service) run(ctx context.Context, name string) (Report, error) {
	if !s.allowRegistry(domains.TLD(name)) {
		return Report{}, ErrRegistryBusy
	}
	r := Report{Domain: name, CheckedAt: s.now().UTC(), Status: StatusUnknown, RegistryStatus: []string{}, Nameservers: []string{}}
	reg, rerr := s.rdap.Registration(ctx, name)
	if rerr == nil {
		r.Source = domains.SourceRDAP
		r.Registrar, r.CreatedAt, r.UpdatedAt, r.DNSSEC = reg.Registrar, reg.CreatedAt, reg.UpdatedAt, reg.DNSSEC
		r.RegistryStatus = append(r.RegistryStatus, reg.Statuses...)
		r.Nameservers = append(r.Nameservers, reg.Nameservers...)
		if reg.ExpiresAt != nil {
			s.setExpiry(&r, *reg.ExpiresAt)
			return r, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	var un *UnavailableError
	rdapUnavailable := errors.As(rerr, &un)
	if rdapUnavailable && un.Final {
		return Report{}, ErrNotRegistered
	}
	// No expiry date from RDAP (none published, no RDAP service, or RDAP failing): WHOIS may still have one.
	if s.whois != nil {
		res, werr := s.whois.Lookup(ctx, name)
		if werr == nil {
			if r.Source == "" {
				r.Source = domains.SourceWHOIS
			}
			s.setExpiry(&r, res.ExpiresAt)
			return r, nil
		}
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		var wun *UnavailableError
		if rerr != nil && rdapUnavailable && un.NoRDAP && errors.As(werr, &wun) {
			return Report{}, werr // WHOIS is this registry's only protocol, so its reason is the useful one
		}
	}
	switch {
	case rerr == nil:
		return r, nil // a record without an expiry date is still worth showing
	case rdapUnavailable:
		return Report{}, rerr
	}
	return Report{}, ErrUnreachable
}

func (s *Service) setExpiry(r *Report, at time.Time) {
	at = at.UTC()
	now := s.now()
	days := domains.DaysRemaining(at, now)
	r.ExpiresAt, r.DaysRemaining, r.Status = &at, &days, domains.Status(at, now)
}

// allowRegistry counts one fresh lookup for a top-level domain, and refuses it when the registry has had RegistryBudget of them in the last minute.
func (s *Service) allowRegistry(tld string) bool {
	tld = strings.ToLower(tld)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if len(s.perTLD) >= maxTLDs {
		for k, ts := range s.perTLD {
			if len(ts) == 0 || now.Sub(ts[len(ts)-1]) >= registrySpan {
				delete(s.perTLD, k)
			}
		}
	}
	var kept []time.Time
	for _, t := range s.perTLD[tld] {
		if now.Sub(t) < registrySpan {
			kept = append(kept, t)
		}
	}
	if len(kept) >= RegistryBudget {
		s.perTLD[tld] = kept
		return false
	}
	s.perTLD[tld] = append(kept, now)
	return true
}
