package domaincheck

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"hawkeye/internal/domains"
)

type fakeRDAP struct {
	reg   domains.Registration
	err   error
	calls atomic.Int32
	asked atomic.Value
}

func (f *fakeRDAP) Registration(_ context.Context, name string) (domains.Registration, error) {
	f.calls.Add(1)
	f.asked.Store(name)
	return f.reg, f.err
}

type fakeWHOIS struct {
	res   domains.Result
	err   error
	calls atomic.Int32
}

func (f *fakeWHOIS) Lookup(context.Context, string) (domains.Result, error) {
	f.calls.Add(1)
	return f.res, f.err
}

var now = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

func at(days int) *time.Time { t := now.Add(time.Duration(days) * 24 * time.Hour); return &t }

func service(r Registry, w domains.Looker) *Service {
	s := New(r, w)
	s.now = func() time.Time { return now }
	return s
}

func TestARegistrationIsReportedForTheRegisteredDomain(t *testing.T) {
	signed := true
	rdap := &fakeRDAP{reg: domains.Registration{Registrar: "Example Registrar, Inc.", CreatedAt: at(-4000), UpdatedAt: at(-30), ExpiresAt: at(200),
		Statuses: []string{"client transfer prohibited"}, Nameservers: []string{"ns1.example.net"}, DNSSEC: &signed}}
	whois := &fakeWHOIS{}
	r, err := service(rdap, whois).Inspect(context.Background(), "https://WWW.Example.co.uk/path?x=1")
	if err != nil {
		t.Fatal(err)
	}
	if rdap.asked.Load() != "example.co.uk" || r.Domain != "example.co.uk" || r.Host != "www.example.co.uk" {
		t.Errorf("asked %v, report %+v", rdap.asked.Load(), r)
	}
	if r.Source != "rdap" || r.Status != "valid" || r.DaysRemaining == nil || *r.DaysRemaining != 200 || r.Registrar != "Example Registrar, Inc." ||
		len(r.RegistryStatus) != 1 || len(r.Nameservers) != 1 || r.DNSSEC == nil || !*r.DNSSEC || r.CreatedAt == nil || r.UpdatedAt == nil {
		t.Errorf("%+v", r)
	}
	if whois.calls.Load() != 0 {
		t.Error("WHOIS is not asked when RDAP has the expiry date")
	}
}

func TestExpiringAndExpiredDomains(t *testing.T) {
	for days, want := range map[int]string{20: "expiring", -3: "expired", 31: "valid"} {
		r, err := service(&fakeRDAP{reg: domains.Registration{ExpiresAt: at(days)}}, nil).Inspect(context.Background(), "example.com")
		if err != nil || r.Status != want {
			t.Errorf("%d days: %+v %v", days, r, err)
		}
	}
}

func TestWHOISFillsInTheExpiryDateWhenRDAPHasNone(t *testing.T) {
	// A record without a date: the other facts stay, and WHOIS supplies the date.
	rdap := &fakeRDAP{reg: domains.Registration{Nameservers: []string{"ns1.example.de"}}}
	r, err := service(rdap, &fakeWHOIS{res: domains.Result{ExpiresAt: *at(90), Source: "whois"}}).Inspect(context.Background(), "example.de")
	if err != nil || r.Source != "rdap" || r.Status != "valid" || len(r.Nameservers) != 1 {
		t.Errorf("%+v %v", r, err)
	}
	// No date anywhere: the record is still shown, with an unknown status.
	r, err = service(rdap, &fakeWHOIS{err: &domains.UnavailableError{Reason: "redacted"}}).Inspect(context.Background(), "example.de")
	if err != nil || r.Status != StatusUnknown || r.ExpiresAt != nil || len(r.Nameservers) != 1 {
		t.Errorf("%+v %v", r, err)
	}
	// No RDAP service at all: WHOIS is the source.
	noRDAP := &fakeRDAP{err: &domains.UnavailableError{Reason: "The registry for .es domains does not publish expiry dates.", NoRDAP: true}}
	r, err = service(noRDAP, &fakeWHOIS{res: domains.Result{ExpiresAt: *at(10)}}).Inspect(context.Background(), "example.es")
	if err != nil || r.Source != "whois" || r.Status != "expiring" || r.Registrar != "" {
		t.Errorf("%+v %v", r, err)
	}
	// RDAP failing: WHOIS can still answer.
	r, err = service(&fakeRDAP{err: errors.New("timeout")}, &fakeWHOIS{res: domains.Result{ExpiresAt: *at(400)}}).Inspect(context.Background(), "example.com")
	if err != nil || r.Source != "whois" {
		t.Errorf("%+v %v", r, err)
	}
}

func TestWhatCannotBeAnswered(t *testing.T) {
	ctx := context.Background()
	if _, err := service(&fakeRDAP{err: &domains.UnavailableError{Reason: "no record", Final: true}}, &fakeWHOIS{}).Inspect(ctx, "unregistered-example.com"); !errors.Is(err, ErrNotRegistered) {
		t.Errorf("not registered: %v", err)
	}
	whoisReason := &domains.UnavailableError{Reason: "The registry for .es domains does not publish expiry dates."}
	noRDAP := &fakeRDAP{err: &domains.UnavailableError{Reason: "no RDAP", NoRDAP: true}}
	if _, err := service(noRDAP, &fakeWHOIS{err: whoisReason}).Inspect(ctx, "example.es"); err != whoisReason {
		t.Errorf("WHOIS is this registry's only protocol, so its reason is given: %v", err)
	}
	if _, err := service(&fakeRDAP{err: errors.New("HTTP 429")}, &fakeWHOIS{err: errors.New("timeout")}).Inspect(ctx, "example.com"); !errors.Is(err, ErrUnreachable) {
		t.Errorf("both failing: %v", err)
	}
	var un *UnavailableError
	if _, err := service(&fakeRDAP{err: &domains.UnavailableError{Reason: "x"}}, nil).Inspect(ctx, "example.com"); !errors.As(err, &un) {
		t.Errorf("RDAP's reason, with no WHOIS to try: %v", err)
	}
}

func TestOnlyRegistrableDomainsAreLookedUp(t *testing.T) {
	rdap := &fakeRDAP{reg: domains.Registration{ExpiresAt: at(100)}}
	s := service(rdap, nil)
	for _, in := range []string{"", "localhost", "10.0.0.1", "printer.local", "intranet", "my-site.github.io", "com", "co.uk"} {
		var invalid *InvalidHostError
		if _, err := s.Inspect(context.Background(), in); !errors.As(err, &invalid) {
			t.Errorf("%q: %v", in, err)
		}
	}
	if rdap.calls.Load() != 0 {
		t.Error("no registry is asked about a name it cannot answer for")
	}
}

func TestEachRegistryHasABudgetPerMinute(t *testing.T) {
	rdap := &fakeRDAP{reg: domains.Registration{ExpiresAt: at(100)}}
	s := service(rdap, nil)
	clock := now
	s.now = func() time.Time { return clock }
	ctx := context.Background()
	// Different names, so neither the cache nor the per-domain budget applies: only the registry's.
	for i := 0; i < RegistryBudget; i++ {
		if _, err := s.Inspect(ctx, "example"+string(rune('a'+i))+".com"); err != nil {
			t.Fatalf("lookup %d: %v", i, err)
		}
	}
	if _, err := s.Inspect(ctx, "another-example.com"); !errors.Is(err, ErrRegistryBusy) {
		t.Errorf("over the .com budget: %v", err)
	}
	if _, err := s.Inspect(ctx, "example.org"); err != nil {
		t.Errorf("another registry has its own budget: %v", err)
	}
	if _, err := s.Inspect(ctx, "examplea.com"); err != nil {
		t.Errorf("a cached answer spends nothing: %v", err)
	}
	clock = clock.Add(registrySpan)
	if _, err := s.Inspect(ctx, "another-example.com"); err != nil {
		t.Errorf("a minute later: %v", err)
	}
}

func TestAnswersAreReused(t *testing.T) {
	rdap := &fakeRDAP{reg: domains.Registration{ExpiresAt: at(100)}}
	s := service(rdap, nil)
	for _, in := range []string{"example.com", "www.example.com", "https://EXAMPLE.com/"} {
		if _, err := s.Inspect(context.Background(), in); err != nil {
			t.Fatal(err)
		}
	}
	if n := rdap.calls.Load(); n != 1 {
		t.Errorf("names under one domain share its answer: %d registry calls", n)
	}
}
