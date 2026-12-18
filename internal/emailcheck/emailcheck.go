// Package emailcheck tells whether a domain can be faked in email: it reads the domain's SPF and DMARC records and judges each one. It is the
// email part of the free website security report (docs/plan-security-report.md).
//
// The records come from public resolvers (internal/dnslookup), so nothing connects to the domain asked about. They sit on the registered domain
// (example.co.uk), whichever name under it was typed. A lookup that failed is reported as unknown, never as a missing record. The records are
// judged as written: SPF's include: and redirect= are not followed. DKIM isn't checked, since its records can't be found without knowing the
// selector each mail provider uses.
package emailcheck

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"hawkeye/internal/dnslookup"
	"hawkeye/internal/domains"
	"hawkeye/internal/publichost"
	"hawkeye/internal/toolguard"
)

// Resolver reads a name's TXT records in full; *dnslookup.Service is one.
type Resolver interface {
	TXT(ctx context.Context, name string) (values []string, exists bool, err error)
}

// Results of a finding.
const (
	Pass    = "pass"    // set, and set well
	Warn    = "warn"    // missing or weak where the risk is smaller
	Fail    = "fail"    // missing, or set in a way that protects nothing
	Unknown = "unknown" // the lookup failed, so there is nothing to judge
)

// Finding IDs.
const (
	IDDMARC = "dmarc"
	IDSPF   = "spf"
)

// Codes say what was found.
const (
	CodeOK             = "ok"
	CodeMissing        = "missing"
	CodeUnavailable    = "unavailable"
	CodeInvalid        = "invalid"         // DMARC: several records, or no usable version or policy
	CodeMonitorOnly    = "monitor_only"    // DMARC: p=none, with reports sent somewhere
	CodeNoReports      = "no_reports"      // DMARC: p=none and no rua, so nobody hears about fakes either
	CodePartial        = "partial"         // DMARC: p=quarantine for only a share of the mail
	CodeSubdomainsOpen = "subdomains_open" // DMARC: the domain is protected, but sp=none leaves its subdomains out
	CodeMultiple       = "multiple"        // SPF: several records, which mail servers treat as an error
	CodeAllowAll       = "allow_all"       // SPF: +all
	CodeNeutral        = "neutral"         // SPF: ?all
	CodeNoAll          = "no_all"          // SPF: no all and no redirect=
)

// Finding is the verdict on one of the two records.
type Finding struct {
	ID     string `json:"id"`              // IDDMARC or IDSPF
	Result string `json:"result"`          // Pass, Warn, Fail or Unknown
	Code   string `json:"code"`            // one of the codes
	Value  string `json:"value,omitempty"` // the record, shortened
}

// Report is the answer for one domain: always both findings, DMARC first.
type Report struct {
	Domain    string    `json:"domain"`         // the registered domain that was checked
	Host      string    `json:"host,omitempty"` // what was asked about, when it was a name under the domain
	CheckedAt time.Time `json:"checked_at"`
	Findings  []Finding `json:"findings"`
}

const (
	totalTimeout = 8 * time.Second
	cacheTTL     = 30 * time.Second // short: a visitor who just fixed a record will check again
	maxValue     = 400
)

type Service struct {
	resolver Resolver
	now      func() time.Time
	guard    *toolguard.Guard[Report]
}

func New(r Resolver) *Service {
	return &Service{resolver: r, now: time.Now, guard: toolguard.New[Report](toolguard.Options{Timeout: totalTimeout, CacheTTL: cacheTTL})}
}

// Inspect checks the domain of the host a visitor typed. Errors are dnslookup.ErrNotFound, dnslookup.ErrUnavailable (neither record could be
// looked up), *publichost.InvalidHostError, toolguard's errors, or the context's error.
func (s *Service) Inspect(ctx context.Context, input string) (Report, error) {
	t, err := publichost.Parse(input)
	if err != nil {
		return Report{}, err
	}
	name, ok := domains.Registrable(t.Host)
	if !ok {
		return Report{}, &publichost.InvalidHostError{Reason: "That name belongs to its provider’s domain, so it has no email settings of its own."}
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

func (s *Service) run(ctx context.Context, domain string) (Report, error) {
	type answer struct {
		values []string
		exists bool
		err    error
	}
	var spfTXT, dmarcTXT answer
	var wg sync.WaitGroup
	wg.Go(func() { spfTXT.values, spfTXT.exists, spfTXT.err = s.resolver.TXT(ctx, domain) })
	wg.Go(func() { dmarcTXT.values, dmarcTXT.exists, dmarcTXT.err = s.resolver.TXT(ctx, "_dmarc."+domain) })
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	if spfTXT.err == nil && !spfTXT.exists {
		return Report{}, dnslookup.ErrNotFound
	}
	if spfTXT.err != nil && dmarcTXT.err != nil {
		return Report{}, spfTXT.err
	}
	dmarcFinding := Finding{ID: IDDMARC, Result: Unknown, Code: CodeUnavailable}
	if dmarcTXT.err == nil {
		dmarcFinding = dmarc(dmarcTXT.values)
	}
	spfFinding := Finding{ID: IDSPF, Result: Unknown, Code: CodeUnavailable}
	if spfTXT.err == nil {
		spfFinding = spf(spfTXT.values)
	}
	return Report{Domain: domain, CheckedAt: s.now().UTC(), Findings: []Finding{dmarcFinding, spfFinding}}, nil
}

// dmarc judges the TXT records of _dmarc.<domain> (RFC 7489). A domain with several DMARC records is treated as having none. The version must be
// exactly DMARC1: mail servers skip a record that writes it any other way.
func dmarc(values []string) Finding {
	var found []string
	miswritten := ""
	for _, v := range values {
		first, _, _ := strings.Cut(v, ";")
		switch tag, val := tagValue(first); {
		case tag != "v":
		case val == "DMARC1":
			found = append(found, v)
		case strings.EqualFold(val, "DMARC1"):
			miswritten = v
		}
	}
	f := Finding{ID: IDDMARC}
	if len(found) == 0 && miswritten != "" {
		f.Result, f.Code, f.Value = Fail, CodeInvalid, shorten(miswritten)
		return f
	}
	if len(found) == 0 {
		f.Result, f.Code = Fail, CodeMissing
		return f
	}
	f.Value = shorten(found[0])
	if len(found) > 1 {
		f.Result, f.Code = Fail, CodeInvalid
		return f
	}
	tags := map[string]string{}
	for _, part := range strings.Split(found[0], ";") {
		tag, val := tagValue(part)
		if _, seen := tags[tag]; !seen {
			tags[tag] = val
		}
	}
	policy := strings.ToLower(tags["p"])
	pct, err := strconv.Atoi(tags["pct"])
	if err != nil {
		pct = 100 // absent, or not a number
	}
	switch {
	case policy == "none" && tags["rua"] == "":
		f.Result, f.Code = Warn, CodeNoReports
	case policy == "none":
		f.Result, f.Code = Warn, CodeMonitorOnly
	case policy != "quarantine" && policy != "reject":
		f.Result, f.Code = Fail, CodeInvalid
	case policy == "quarantine" && pct < 100: // the rest is delivered; with p=reject it is quarantined, which still protects (section 6.6.4)
		f.Result, f.Code = Warn, CodePartial
	case strings.EqualFold(tags["sp"], "none"):
		f.Result, f.Code = Warn, CodeSubdomainsOpen
	default:
		f.Result, f.Code = Pass, CodeOK
	}
	return f
}

// tagValue reads one "tag = value" of a DMARC record, the tag in lower case.
func tagValue(part string) (tag, value string) {
	k, v, _ := strings.Cut(part, "=")
	return strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
}

// spf judges a domain's TXT records (RFC 7208). Only the first all counts: nothing after it is read, and it makes redirect= irrelevant.
func spf(values []string) Finding {
	var found []string
	for _, v := range values {
		if terms := strings.Fields(v); len(terms) > 0 && strings.EqualFold(terms[0], "v=spf1") {
			found = append(found, v)
		}
	}
	f := Finding{ID: IDSPF}
	if len(found) == 0 {
		f.Result, f.Code = Warn, CodeMissing
		return f
	}
	f.Value = shorten(found[0])
	if len(found) > 1 {
		f.Result, f.Code = Fail, CodeMultiple
		return f
	}
	redirect := false
	for _, term := range strings.Fields(strings.ToLower(found[0]))[1:] {
		switch {
		case term == "all" || term == "+all":
			f.Result, f.Code = Fail, CodeAllowAll
			return f
		case term == "?all":
			f.Result, f.Code = Warn, CodeNeutral
			return f
		case term == "~all" || term == "-all":
			f.Result, f.Code = Pass, CodeOK
			return f
		case strings.HasPrefix(term, "redirect="):
			redirect = true
		}
	}
	if redirect {
		f.Result, f.Code = Pass, CodeOK
		return f
	}
	f.Result, f.Code = Warn, CodeNoAll
	return f
}

func shorten(s string) string {
	if r := []rune(s); len(r) > maxValue {
		return string(r[:maxValue]) + "…"
	}
	return s
}
