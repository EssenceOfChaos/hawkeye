package emailcheck

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"hawkeye/internal/dnslookup"
	"hawkeye/internal/publichost"
)

// records is a fake resolver: the TXT records of each name. A name that isn't listed doesn't exist.
type records struct {
	txt    map[string][]string
	broken map[string]bool // lookups of these names fail
	mu     sync.Mutex
	asked  []string
}

func (r *records) TXT(_ context.Context, name string) ([]string, bool, error) {
	r.mu.Lock()
	r.asked = append(r.asked, name)
	r.mu.Unlock()
	if r.broken[name] {
		return nil, false, dnslookup.ErrUnavailable
	}
	v, ok := r.txt[name]
	return v, ok, nil
}

func inspect(t *testing.T, r *records, host string) Report {
	t.Helper()
	rep, err := New(r).Inspect(context.Background(), host)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Findings) != 2 || rep.Findings[0].ID != "dmarc" || rep.Findings[1].ID != "spf" {
		t.Fatalf("findings must be dmarc, then spf: %+v", rep.Findings)
	}
	return rep
}

func TestDMARC(t *testing.T) {
	for name, c := range map[string]struct {
		records      []string
		code, result string
	}{
		"no records":              {nil, "missing", "fail"},
		"another record only":     {[]string{"google-site-verification=x"}, "missing", "fail"},
		"a later version":         {[]string{"v=DMARC12; p=reject"}, "missing", "fail"},
		"two records":             {[]string{"v=DMARC1; p=reject", "v=DMARC1; p=none"}, "invalid", "fail"},
		"no policy":               {[]string{"v=DMARC1; rua=mailto:a@example.com"}, "invalid", "fail"},
		"an unknown policy":       {[]string{"v=DMARC1; p=block"}, "invalid", "fail"},
		"a subdomain policy only": {[]string{"v=DMARC1; sp=reject"}, "invalid", "fail"},
		"watching":                {[]string{"v=DMARC1; p=none; rua=mailto:a@example.com"}, "monitor_only", "warn"},
		"watching, unreported":    {[]string{"v=DMARC1; p=none"}, "no_reports", "warn"},
		"watching, empty rua":     {[]string{"v=DMARC1; p=none; rua="}, "no_reports", "warn"},
		"quarantine":              {[]string{"v=DMARC1; p=quarantine"}, "ok", "pass"},
		"quarantine some":         {[]string{"v=DMARC1; p=quarantine; pct=20"}, "partial", "warn"},
		"quarantine none":         {[]string{"v=DMARC1; p=quarantine; pct=0"}, "partial", "warn"},
		"quarantine all":          {[]string{"v=DMARC1; p=quarantine; pct=100"}, "ok", "pass"},
		"an unreadable pct":       {[]string{"v=DMARC1; p=quarantine; pct=x"}, "ok", "pass"},
		"reject some":             {[]string{"v=DMARC1; p=reject; pct=20"}, "ok", "pass"}, // the rest is quarantined
		"subdomains left open":    {[]string{"v=DMARC1; p=reject; sp=none"}, "subdomains_open", "warn"},
		"subdomains quarantined":  {[]string{"v=DMARC1; p=reject; sp=quarantine"}, "ok", "pass"},
		"reject":                  {[]string{"v=DMARC1;p=reject"}, "ok", "pass"},
		"odd case and spaces":     {[]string{"V=DMARC1 ; P = Reject"}, "ok", "pass"},
		"version in small type":   {[]string{"v=dmarc1; p=reject"}, "invalid", "fail"}, // must be exactly DMARC1
		"small type and a good":   {[]string{"v=dmarc1; p=none", "v=DMARC1; p=reject"}, "ok", "pass"},
		"beside another record":   {[]string{"something else", "v=DMARC1; p=reject;"}, "ok", "pass"},
	} {
		t.Run(name, func(t *testing.T) {
			r := &records{txt: map[string][]string{"example.com": {}, "_dmarc.example.com": c.records}}
			if f := inspect(t, r, "example.com").Findings[0]; f.Code != c.code || f.Result != c.result {
				t.Errorf("got %s/%s, want %s/%s", f.Code, f.Result, c.code, c.result)
			}
		})
	}
	t.Run("the name doesn't exist", func(t *testing.T) {
		if f := inspect(t, &records{txt: map[string][]string{"example.com": {}}}, "example.com").Findings[0]; f.Code != "missing" || f.Result != "fail" {
			t.Errorf("%+v", f)
		}
	})
}

func TestSPF(t *testing.T) {
	for name, c := range map[string]struct {
		records      []string
		code, result string
	}{
		"no records":              {nil, "missing", "warn"},
		"a later version":         {[]string{"v=spf10 -all"}, "missing", "warn"},
		"two records":             {[]string{"v=spf1 -all", "v=spf1 a ~all"}, "multiple", "fail"},
		"plus all":                {[]string{"v=spf1 +all"}, "allow_all", "fail"},
		"bare all, in capitals":   {[]string{"v=spf1 a ALL"}, "allow_all", "fail"},
		"neutral":                 {[]string{"v=spf1 mx ?all"}, "neutral", "warn"},
		"no all":                  {[]string{"v=spf1 include:_spf.example.net"}, "no_all", "warn"},
		"nothing but the version": {[]string{"v=spf1"}, "no_all", "warn"},
		"soft fail":               {[]string{"v=spf1 include:_spf.example.net ~all"}, "ok", "pass"},
		"hard fail":               {[]string{"V=SPF1 -ALL"}, "ok", "pass"},
		"redirect":                {[]string{"v=spf1 redirect=_spf.example.net"}, "ok", "pass"},
		"the first all counts":    {[]string{"v=spf1 -all +all"}, "ok", "pass"},
		"a host named all":        {[]string{"v=spf1 include:all a:all.example.com -all"}, "ok", "pass"},
	} {
		t.Run(name, func(t *testing.T) {
			r := &records{txt: map[string][]string{"example.com": c.records}}
			if f := inspect(t, r, "example.com").Findings[1]; f.Code != c.code || f.Result != c.result {
				t.Errorf("got %s/%s, want %s/%s", f.Code, f.Result, c.code, c.result)
			}
		})
	}
}

func TestTheRecordIsShownShortened(t *testing.T) {
	long := "v=spf1 " + strings.Repeat("ip4:192.0.2.1 ", 110) + "-all"
	f := inspect(t, &records{txt: map[string][]string{"example.com": {long}}}, "example.com").Findings[1]
	if f.Code != "ok" || len([]rune(f.Value)) != 401 || !strings.HasSuffix(f.Value, "…") {
		t.Errorf("%s, %d characters", f.Code, len([]rune(f.Value)))
	}
}

func TestInspectUsesTheRegisteredDomain(t *testing.T) {
	r := &records{txt: map[string][]string{"example.co.uk": {"v=spf1 -all"}, "_dmarc.example.co.uk": {"v=DMARC1; p=reject"}}}
	s := New(r)
	rep, err := s.Inspect(context.Background(), "https://shop.example.co.uk/x")
	if err != nil || rep.Domain != "example.co.uk" || rep.Host != "shop.example.co.uk" || rep.CheckedAt.IsZero() {
		t.Fatalf("%+v %v", rep, err)
	}
	slices.Sort(r.asked)
	if !slices.Equal(r.asked, []string{"_dmarc.example.co.uk", "example.co.uk"}) {
		t.Errorf("asked %v", r.asked)
	}
	// The answer is reused for the domain's other names, without the first one's name in it.
	rep, err = s.Inspect(context.Background(), "example.co.uk")
	if err != nil || rep.Host != "" || len(r.asked) != 2 {
		t.Errorf("%+v %v, %d lookups", rep, err, len(r.asked))
	}
}

func TestAFailedLookupIsUnknownNotMissing(t *testing.T) {
	r := &records{txt: map[string][]string{"example.com": {"v=spf1 -all"}}, broken: map[string]bool{"_dmarc.example.com": true}}
	rep := inspect(t, r, "example.com")
	if d := rep.Findings[0]; d.Result != "unknown" || d.Code != "unavailable" {
		t.Errorf("dmarc: %+v", d)
	}
	if s := rep.Findings[1]; s.Code != "ok" {
		t.Errorf("spf: %+v", s)
	}
	r = &records{txt: map[string][]string{"_dmarc.example.com": {"v=DMARC1; p=reject"}}, broken: map[string]bool{"example.com": true}}
	rep = inspect(t, r, "example.com")
	if rep.Findings[0].Code != "ok" || rep.Findings[1].Result != "unknown" || rep.Findings[1].Code != "unavailable" {
		t.Errorf("%+v", rep.Findings)
	}
	r = &records{broken: map[string]bool{"example.com": true, "_dmarc.example.com": true}}
	if _, err := New(r).Inspect(context.Background(), "example.com"); !errors.Is(err, dnslookup.ErrUnavailable) {
		t.Errorf("both failed: %v", err)
	}
}

func TestAnUnregisteredNameIsNotFound(t *testing.T) {
	for _, broken := range []bool{false, true} {
		r := &records{broken: map[string]bool{"_dmarc.nope-example.com": broken}}
		if _, err := New(r).Inspect(context.Background(), "nope-example.com"); !errors.Is(err, dnslookup.ErrNotFound) {
			t.Errorf("_dmarc failing %v: %v", broken, err)
		}
	}
}

func TestAProviderDomainIsRefused(t *testing.T) {
	r := &records{}
	var invalid *publichost.InvalidHostError
	_, err := New(r).Inspect(context.Background(), "name.github.io")
	if !errors.As(err, &invalid) || invalid.Reason != "That name belongs to its provider’s domain, so it has no email settings of its own." {
		t.Errorf("%v", err)
	}
	for _, in := range []string{"", "127.0.0.1", "localhost", "printer.local"} {
		if _, err := New(r).Inspect(context.Background(), in); !errors.As(err, &invalid) {
			t.Errorf("%q: %v", in, err)
		}
	}
	if len(r.asked) != 0 {
		t.Errorf("looked up %v", r.asked)
	}
}
