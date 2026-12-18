// Package dnslookup answers "what are this domain's DNS records?" for the free DNS lookup tool: the A, AAAA, CNAME, MX, NS, TXT, SOA and CAA
// records of one public name, with their TTLs.
//
// The records are shown to an anonymous visitor, so they are never asked of this server's own resolver, which could answer from a view of our
// own network (docs/security.md, "DNS monitors": a monitor never shows its answers for that reason). Every query goes to a public resolver over
// DNS-over-HTTPS (RFC 8484), Cloudflare first and Google Public DNS when Cloudflare does not answer: they see only what anyone on the internet
// sees. Because the answers are public, a private address in them is shown (and marked), not refused.
//
// Nothing connects to the records' addresses. The shared limits of internal/toolguard apply (a short cache, a cap on lookups at once and a
// budget per name), and the per-visitor limits are applied by the API in front of it.
package dnslookup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/net/dns/dnsmessage"

	"hawkeye/internal/publichost"
	"hawkeye/internal/safehttp"
	"hawkeye/internal/toolguard"
)

// ErrNotFound means the name does not exist (NXDOMAIN).
var ErrNotFound = errors.New("domain not found")

// ErrUnavailable means no resolver answered any of the queries.
var ErrUnavailable = errors.New("no resolver answered")

// ErrBusy, TargetLimitedError and InvalidHostError come from the shared limits and the input parser.
var ErrBusy = toolguard.ErrBusy

type TargetLimitedError = toolguard.TargetLimitedError
type InvalidHostError = publichost.InvalidHostError

// typeCAA is not one of dnsmessage's named types.
const typeCAA = dnsmessage.Type(257)

// Types are the record types looked up, in the order they are shown.
var Types = []struct {
	Name string
	Type dnsmessage.Type
}{
	{"A", dnsmessage.TypeA}, {"AAAA", dnsmessage.TypeAAAA}, {"CNAME", dnsmessage.TypeCNAME}, {"MX", dnsmessage.TypeMX},
	{"NS", dnsmessage.TypeNS}, {"TXT", dnsmessage.TypeTXT}, {"SOA", dnsmessage.TypeSOA}, {"CAA", typeCAA},
}

const (
	// MaxRecords is how many records of one type are returned; More counts the rest.
	MaxRecords = 50
	// MaxValue is the longest value returned, in characters (long enough for a DKIM key or a long SPF record).
	MaxValue = 1024

	queryTimeout = 3 * time.Second // per resolver, so a slow first one leaves time for the second
	totalTimeout = 8 * time.Second
	// Short, because a visitor who just changed a record will look again; the resolvers cache by TTL anyway.
	cacheTTL     = 30 * time.Second
	maxBodyBytes = 64 << 10
)

// Record is one answer: its value as text (MX "10 mail.example.com", SOA in the order dig prints it, CAA `0 issue "letsencrypt.org"`) and its TTL in seconds.
type Record struct {
	Value string `json:"value"`
	TTL   uint32 `json:"ttl"`
	// Private marks an A or AAAA answer that is not a public internet address (for example 10.0.0.5): the record exists publicly, but the
	// address is only reachable inside some network.
	Private bool `json:"private,omitempty"`
}

// Section is the answer for one record type. Failed means neither resolver answered for this type; Records is then empty.
type Section struct {
	Type    string   `json:"type"`
	Records []Record `json:"records"`
	More    int      `json:"more,omitempty"` // records left out after MaxRecords
	Failed  bool     `json:"failed,omitempty"`
}

// Report is the answer for one name.
type Report struct {
	Host      string    `json:"host"`
	CheckedAt time.Time `json:"checked_at"`
	// Resolvers names the public resolvers that answered, in the order tried.
	Resolvers []string `json:"resolvers"`
	// DNSSEC is true when the resolver validated the answers with DNSSEC (the AD flag).
	DNSSEC   bool      `json:"dnssec"`
	Sections []Section `json:"sections"`
}

// Exchanger sends one DNS query in wire format and returns the response in wire format.
type Exchanger interface {
	Exchange(ctx context.Context, query []byte) ([]byte, error)
}

// Resolver is a public resolver: the name shown to visitors and how to reach it.
type Resolver struct {
	Name string
	X    Exchanger
}

// DoH sends queries to a DNS-over-HTTPS endpoint (RFC 8484, POST).
type DoH struct {
	URL    string
	Client *http.Client
}

func (d DoH) Exchange(ctx context.Context, query []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.URL, bytes.NewReader(query))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")
	resp, err := d.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered HTTP %d", d.URL, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
}

// PublicResolvers are the production resolvers: Cloudflare, then Google Public DNS.
func PublicResolvers() []Resolver {
	client := &http.Client{Timeout: queryTimeout, Transport: &http.Transport{Proxy: nil, ForceAttemptHTTP2: true, MaxIdleConnsPerHost: 8, IdleConnTimeout: time.Minute}}
	return []Resolver{
		{Name: "Cloudflare (1.1.1.1)", X: DoH{URL: "https://cloudflare-dns.com/dns-query", Client: client}},
		{Name: "Google Public DNS (8.8.8.8)", X: DoH{URL: "https://dns.google/dns-query", Client: client}},
	}
}

type Service struct {
	resolvers []Resolver
	now       func() time.Time
	guard     *toolguard.Guard[Report]
}

// New builds a Service that asks resolvers in order (PublicResolvers in production).
func New(resolvers []Resolver) *Service {
	return &Service{resolvers: resolvers, now: time.Now, guard: toolguard.New[Report](toolguard.Options{Timeout: totalTimeout, CacheTTL: cacheTTL})}
}

// Inspect looks up the records of the name a visitor typed (a domain, or a URL whose host is used). Errors are ErrNotFound, ErrUnavailable,
// ErrBusy, *TargetLimitedError, *InvalidHostError, or the context's error.
func (s *Service) Inspect(ctx context.Context, input string) (Report, error) {
	host, err := publichost.ParseDNSName(input)
	if err != nil {
		return Report{}, err
	}
	return s.guard.Do(ctx, host, func(ctx context.Context) (Report, error) { return s.run(ctx, host) })
}

// answer is what one query found.
type answer struct {
	section  Section
	notFound bool   // NXDOMAIN
	ad       bool   // the resolver validated it with DNSSEC
	resolver string // who answered; empty when nobody did
}

func (s *Service) run(ctx context.Context, host string) (Report, error) {
	answers := make([]answer, len(Types))
	var wg sync.WaitGroup
	for i, t := range Types {
		wg.Go(func() { answers[i] = s.query(ctx, host, t.Name, t.Type) })
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}

	r := Report{Host: host, CheckedAt: s.now().UTC(), Resolvers: []string{}}
	answered, notFound := 0, 0
	for _, a := range answers {
		r.Sections = append(r.Sections, capped(a.section))
		if a.resolver == "" {
			continue
		}
		answered++
		if a.notFound {
			notFound++
		}
		if !slices.Contains(r.Resolvers, a.resolver) {
			r.Resolvers = append(r.Resolvers, a.resolver)
		}
	}
	switch {
	case answered == 0:
		return Report{}, ErrUnavailable
	case notFound == answered:
		return Report{}, ErrNotFound
	}
	// Resolvers are listed in the order they are tried, not the order they happened to answer.
	slices.SortFunc(r.Resolvers, func(a, b string) int { return s.rank(a) - s.rank(b) })
	r.DNSSEC = answers[0].ad // the A query's flag: the zone is signed and the chain validated
	return r, nil
}

// TXT returns every TXT record of name in full, for callers that judge the records: Inspect cuts long answers to what a page can show, and a
// record that was cut off would look missing or broken. exists is false when the name doesn't exist. The error is ErrUnavailable when no
// resolver gave a definite answer, or the context's. It applies none of Inspect's limits: name must already be a checked host name, and the
// caller limits how often it asks.
func (s *Service) TXT(ctx context.Context, name string) (values []string, exists bool, err error) {
	a := s.query(ctx, name, "TXT", dnsmessage.TypeTXT)
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if a.resolver == "" {
		return nil, false, ErrUnavailable
	}
	for _, r := range a.section.Records {
		values = append(values, r.Value)
	}
	return values, !a.notFound, nil
}

func (s *Service) rank(name string) int {
	return slices.IndexFunc(s.resolvers, func(r Resolver) bool { return r.Name == name })
}

// query asks each resolver in turn until one gives a definite answer: records, no records, or NXDOMAIN. A transport error, an unreadable
// response, SERVFAIL or REFUSED moves on to the next.
func (s *Service) query(ctx context.Context, host, name string, qtype dnsmessage.Type) answer {
	failed := answer{section: Section{Type: name, Records: []Record{}, Failed: true}}
	q, err := buildQuery(host, qtype)
	if err != nil {
		return failed
	}
	for _, res := range s.resolvers {
		if ctx.Err() != nil {
			return failed
		}
		qctx, cancel := context.WithTimeout(ctx, queryTimeout)
		raw, err := res.X.Exchange(qctx, q)
		cancel()
		if err != nil {
			continue
		}
		a, ok := parse(raw, name, qtype)
		if !ok {
			continue
		}
		a.resolver = res.Name
		return a
	}
	return failed
}

func buildQuery(host string, qtype dnsmessage.Type) ([]byte, error) {
	// The trailing dot makes the name fully qualified. ID 0 is what RFC 8484 asks for, so responses cache well. AD asks the resolver to say
	// whether it validated the answer (RFC 6840).
	n, err := dnsmessage.NewName(host + ".")
	if err != nil {
		return nil, err
	}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{RecursionDesired: true, AuthenticData: true})
	b.EnableCompression()
	if err := b.StartQuestions(); err != nil {
		return nil, err
	}
	if err := b.Question(dnsmessage.Question{Name: n, Type: qtype, Class: dnsmessage.ClassINET}); err != nil {
		return nil, err
	}
	return b.Finish()
}

// parse reads a response. ok is false when the response says nothing definite (unreadable, truncated, SERVFAIL, REFUSED...).
func parse(raw []byte, name string, qtype dnsmessage.Type) (a answer, ok bool) {
	a.section = Section{Type: name, Records: []Record{}}
	var p dnsmessage.Parser
	h, err := p.Start(raw)
	if err != nil || !h.Response || h.Truncated {
		return a, false
	}
	switch h.RCode {
	case dnsmessage.RCodeSuccess:
	case dnsmessage.RCodeNameError:
		a.notFound = true
		return a, true
	default:
		return a, false
	}
	a.ad = h.AuthenticData
	if err := p.SkipAllQuestions(); err != nil {
		return a, false
	}
	type mx struct {
		pref uint16
		host string
		ttl  uint32
	}
	var mxs []mx
	for {
		rh, err := p.AnswerHeader()
		if errors.Is(err, dnsmessage.ErrSectionDone) {
			break
		}
		if err != nil {
			return a, false
		}
		// A query for an alias also returns the CNAME chain that leads to the records: only records of the type asked for belong here (the
		// CNAME section shows the alias).
		if rh.Type != qtype || rh.Class != dnsmessage.ClassINET {
			if err := p.SkipAnswer(); err != nil {
				return a, false
			}
			continue
		}
		var rec Record
		rec.TTL = rh.TTL
		switch qtype {
		case dnsmessage.TypeA:
			r, err := p.AResource()
			if err != nil {
				return a, false
			}
			ip := netip.AddrFrom4(r.A)
			rec.Value, rec.Private = ip.String(), !safehttp.IsPublicIP(ip)
		case dnsmessage.TypeAAAA:
			r, err := p.AAAAResource()
			if err != nil {
				return a, false
			}
			ip := netip.AddrFrom16(r.AAAA)
			rec.Value, rec.Private = ip.String(), !safehttp.IsPublicIP(ip)
		case dnsmessage.TypeCNAME:
			r, err := p.CNAMEResource()
			if err != nil {
				return a, false
			}
			rec.Value = hostName(r.CNAME)
		case dnsmessage.TypeMX:
			r, err := p.MXResource()
			if err != nil {
				return a, false
			}
			mxs = append(mxs, mx{r.Pref, hostName(r.MX), rh.TTL})
			continue
		case dnsmessage.TypeNS:
			r, err := p.NSResource()
			if err != nil {
				return a, false
			}
			rec.Value = hostName(r.NS)
		case dnsmessage.TypeTXT:
			r, err := p.TXTResource()
			if err != nil {
				return a, false
			}
			rec.Value = text(strings.Join(r.TXT, "")) // a long record is split into strings of up to 255 bytes that mean one value together
		case dnsmessage.TypeSOA:
			r, err := p.SOAResource()
			if err != nil {
				return a, false
			}
			rec.Value = fmt.Sprintf("%s %s %d %d %d %d %d", hostName(r.NS), hostName(r.MBox), r.Serial, r.Refresh, r.Retry, r.Expire, r.MinTTL)
		case typeCAA:
			r, err := p.UnknownResource()
			if err != nil {
				return a, false
			}
			v, ok := caa(r.Data)
			if !ok {
				continue
			}
			rec.Value = v
		}
		a.section.Records = append(a.section.Records, rec)
	}
	// Mail servers by preference, as mail is delivered; the rest in a stable order.
	slices.SortFunc(mxs, func(x, y mx) int {
		if x.pref != y.pref {
			return int(x.pref) - int(y.pref)
		}
		return strings.Compare(x.host, y.host)
	})
	for _, m := range mxs {
		a.section.Records = append(a.section.Records, Record{Value: strconv.Itoa(int(m.pref)) + " " + m.host, TTL: m.ttl})
	}
	if qtype != dnsmessage.TypeMX {
		slices.SortStableFunc(a.section.Records, func(x, y Record) int { return strings.Compare(x.Value, y.Value) })
	}
	return a, true
}

// capped is sec cut to what the public tool shows: MaxRecords records of MaxValue characters.
func capped(sec Section) Section {
	if n := len(sec.Records); n > MaxRecords {
		sec.More = n - MaxRecords
		sec.Records = sec.Records[:MaxRecords]
	}
	for i := range sec.Records {
		sec.Records[i].Value = shorten(sec.Records[i].Value)
	}
	return sec
}

// caa reads a CAA record (RFC 8659): flags, tag length, tag, value.
func caa(d []byte) (string, bool) {
	if len(d) < 2 || int(d[1]) == 0 || len(d) < 2+int(d[1]) {
		return "", false
	}
	tag := text(string(d[2 : 2+d[1]]))
	return fmt.Sprintf("%d %s %q", d[0], tag, text(string(d[2+d[1]:]))), true
}

// hostName is a name without its trailing dot, lowercased. The root stays ".", as in a null MX record ("0 ." means the domain accepts no mail).
func hostName(n dnsmessage.Name) string {
	if s := n.String(); s != "." {
		return strings.ToLower(strings.TrimSuffix(s, "."))
	}
	return "."
}

// text makes a value safe to show as one line: valid UTF-8, with control characters replaced.
func text(s string) string {
	s = strings.ToValidUTF8(s, "�")
	return strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return '�'
		}
		return r
	}, s)
}

func shorten(s string) string {
	if utf8.RuneCountInString(s) <= MaxValue {
		return s
	}
	return string([]rune(s)[:MaxValue]) + "…"
}
