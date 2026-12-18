package dnslookup

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

// zone is a fake resolver: answers by record type, written with dnsmessage's builder so the parser reads real wire format.
type zone struct {
	rcode dnsmessage.RCode
	ad    bool
	fail  error                                               // every exchange fails with this
	build map[dnsmessage.Type]func(*dnsmessage.Builder) error // writes the answers for one type
	mu    sync.Mutex
	asked []dnsmessage.Question
	hdr   []dnsmessage.Header
}

func (z *zone) Exchange(_ context.Context, query []byte) ([]byte, error) {
	var m dnsmessage.Message
	if err := m.Unpack(query); err != nil {
		return nil, err
	}
	z.mu.Lock()
	z.asked = append(z.asked, m.Questions...)
	z.hdr = append(z.hdr, m.Header)
	z.mu.Unlock()
	if z.fail != nil {
		return nil, z.fail
	}
	q := m.Questions[0]
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{Response: true, RecursionAvailable: true, RCode: z.rcode, AuthenticData: z.ad})
	if err := b.StartQuestions(); err != nil {
		return nil, err
	}
	if err := b.Question(q); err != nil {
		return nil, err
	}
	if err := b.StartAnswers(); err != nil {
		return nil, err
	}
	if f := z.build[q.Type]; f != nil {
		if err := f(&b); err != nil {
			return nil, err
		}
	}
	return b.Finish()
}

func name(s string) dnsmessage.Name { return dnsmessage.MustNewName(s) }

func hdr(n string, ttl uint32) dnsmessage.ResourceHeader {
	return dnsmessage.ResourceHeader{Name: name(n), Class: dnsmessage.ClassINET, TTL: ttl}
}

// example is a zone with a record of every type, an alias chain on the A query, and records that need cleaning up.
func example() *zone {
	return &zone{ad: true, build: map[dnsmessage.Type]func(*dnsmessage.Builder) error{
		dnsmessage.TypeA: func(b *dnsmessage.Builder) error {
			// The CNAME that leads to the addresses comes first, as resolvers send it: it belongs in the CNAME section, not here.
			if err := b.CNAMEResource(hdr("example.com.", 60), dnsmessage.CNAMEResource{CNAME: name("edge.cdn.example.net.")}); err != nil {
				return err
			}
			if err := b.AResource(hdr("edge.cdn.example.net.", 300), dnsmessage.AResource{A: [4]byte{93, 184, 216, 34}}); err != nil {
				return err
			}
			return b.AResource(hdr("edge.cdn.example.net.", 300), dnsmessage.AResource{A: [4]byte{10, 0, 0, 5}})
		},
		dnsmessage.TypeAAAA: func(b *dnsmessage.Builder) error {
			return b.AAAAResource(hdr("example.com.", 300), dnsmessage.AAAAResource{AAAA: [16]byte{0x26, 0x06, 0x28, 0x00, 0x02, 0x20, 0, 1, 0x2, 0x48, 0x18, 0x93, 0x25, 0xc8, 0x19, 0x46}})
		},
		dnsmessage.TypeCNAME: func(b *dnsmessage.Builder) error {
			return b.CNAMEResource(hdr("example.com.", 60), dnsmessage.CNAMEResource{CNAME: name("Edge.CDN.example.net.")})
		},
		dnsmessage.TypeMX: func(b *dnsmessage.Builder) error {
			for _, m := range []dnsmessage.MXResource{{Pref: 20, MX: name("b.mx.example.com.")}, {Pref: 5, MX: name("Z.mx.example.com.")}, {Pref: 20, MX: name("a.mx.example.com.")}} {
				if err := b.MXResource(hdr("example.com.", 3600), m); err != nil {
					return err
				}
			}
			return nil
		},
		dnsmessage.TypeNS: func(b *dnsmessage.Builder) error {
			if err := b.NSResource(hdr("example.com.", 86400), dnsmessage.NSResource{NS: name("b.iana-servers.net.")}); err != nil {
				return err
			}
			return b.NSResource(hdr("example.com.", 86400), dnsmessage.NSResource{NS: name("a.iana-servers.net.")})
		},
		dnsmessage.TypeTXT: func(b *dnsmessage.Builder) error {
			// One value split over two strings, and one with a control character in it.
			if err := b.TXTResource(hdr("example.com.", 300), dnsmessage.TXTResource{TXT: []string{"v=spf1 include:_spf.example.com ", "-all"}}); err != nil {
				return err
			}
			return b.TXTResource(hdr("example.com.", 300), dnsmessage.TXTResource{TXT: []string{"bad\x07value"}})
		},
		dnsmessage.TypeSOA: func(b *dnsmessage.Builder) error {
			return b.SOAResource(hdr("example.com.", 3600), dnsmessage.SOAResource{NS: name("ns.icann.org."), MBox: name("noc.dns.icann.org."), Serial: 2024081401, Refresh: 7200, Retry: 3600, Expire: 1209600, MinTTL: 3600})
		},
		typeCAA: func(b *dnsmessage.Builder) error {
			h := hdr("example.com.", 3600)
			h.Type = typeCAA
			return b.UnknownResource(h, dnsmessage.UnknownResource{Type: typeCAA, Data: append([]byte{0, 5}, "issueletsencrypt.org"...)})
		},
	}}
}

func lookup(t *testing.T, resolvers ...Resolver) (Report, error) {
	t.Helper()
	return New(resolvers).Inspect(context.Background(), "https://Example.com/some/path?token=x")
}

func section(t *testing.T, r Report, typ string) Section {
	t.Helper()
	for _, s := range r.Sections {
		if s.Type == typ {
			return s
		}
	}
	t.Fatalf("no %s section in %+v", typ, r)
	return Section{}
}

func values(s Section) string {
	var v []string
	for _, r := range s.Records {
		v = append(v, r.Value)
	}
	return strings.Join(v, " | ")
}

func TestEveryRecordTypeIsReadAndShownCleanly(t *testing.T) {
	r, err := lookup(t, Resolver{Name: "Cloudflare (1.1.1.1)", X: example()})
	if err != nil {
		t.Fatal(err)
	}
	if r.Host != "example.com" || !r.DNSSEC || len(r.Resolvers) != 1 || r.Resolvers[0] != "Cloudflare (1.1.1.1)" || r.CheckedAt.IsZero() {
		t.Fatalf("%+v", r)
	}
	var order []string
	for _, s := range r.Sections {
		order = append(order, s.Type)
	}
	if strings.Join(order, ",") != "A,AAAA,CNAME,MX,NS,TXT,SOA,CAA" {
		t.Errorf("sections: %v", order)
	}
	for typ, want := range map[string]string{
		"A":     "10.0.0.5 | 93.184.216.34", // only the addresses, not the CNAME that led to them
		"AAAA":  "2606:2800:220:1:248:1893:25c8:1946",
		"CNAME": "edge.cdn.example.net",
		"MX":    "5 z.mx.example.com | 20 a.mx.example.com | 20 b.mx.example.com", // by preference, as mail is delivered
		"NS":    "a.iana-servers.net | b.iana-servers.net",
		"TXT":   "bad�value | v=spf1 include:_spf.example.com -all", // split strings joined, control characters replaced
		"SOA":   "ns.icann.org noc.dns.icann.org 2024081401 7200 3600 1209600 3600",
		"CAA":   `0 issue "letsencrypt.org"`,
	} {
		if got := values(section(t, r, typ)); got != want {
			t.Errorf("%s: got %q, want %q", typ, got, want)
		}
	}
	a := section(t, r, "A")
	if !a.Records[0].Private || a.Records[1].Private || a.Records[1].TTL != 300 {
		t.Errorf("a private address is shown and marked, a public one is not: %+v", a.Records)
	}
}

func TestQueriesAreFullyQualifiedAndAskForValidation(t *testing.T) {
	z := example()
	if _, err := lookup(t, Resolver{Name: "x", X: z}); err != nil {
		t.Fatal(err)
	}
	if len(z.asked) != len(Types) {
		t.Fatalf("one query per type: %v", z.asked)
	}
	for i, q := range z.asked {
		if q.Name.String() != "example.com." || q.Class != dnsmessage.ClassINET {
			t.Errorf("%v", q)
		}
		if h := z.hdr[i]; !h.RecursionDesired || !h.AuthenticData || h.ID != 0 {
			t.Errorf("header %+v", h)
		}
	}
}

func TestAnotherResolverIsAskedWhenTheFirstFails(t *testing.T) {
	down := &zone{fail: errors.New("connection refused")}
	servfail := &zone{rcode: dnsmessage.RCodeServerFailure}
	for _, first := range []*zone{down, servfail} {
		r, err := lookup(t, Resolver{Name: "Cloudflare", X: first}, Resolver{Name: "Google", X: example()})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(r.Resolvers, ",") != "Google" || values(section(t, r, "NS")) != "a.iana-servers.net | b.iana-servers.net" {
			t.Errorf("%+v", r)
		}
	}
}

func TestATypeNoResolverAnsweredIsMarkedFailed(t *testing.T) {
	z := example()
	broken := &zone{rcode: dnsmessage.RCodeServerFailure}
	mixed := mixedZone{ok: z, broken: broken, failType: dnsmessage.TypeTXT}
	r, err := lookup(t, Resolver{Name: "Cloudflare", X: mixed})
	if err != nil {
		t.Fatal(err)
	}
	if s := section(t, r, "TXT"); !s.Failed || len(s.Records) != 0 {
		t.Errorf("TXT: %+v", s)
	}
	if s := section(t, r, "A"); s.Failed || len(s.Records) != 2 {
		t.Errorf("the other types are still answered: %+v", s)
	}
}

// mixedZone answers one type from broken and the rest from ok.
type mixedZone struct {
	ok, broken *zone
	failType   dnsmessage.Type
}

func (m mixedZone) Exchange(ctx context.Context, q []byte) ([]byte, error) {
	var msg dnsmessage.Message
	if err := msg.Unpack(q); err != nil {
		return nil, err
	}
	if msg.Questions[0].Type == m.failType {
		return m.broken.Exchange(ctx, q)
	}
	return m.ok.Exchange(ctx, q)
}

func TestANameThatDoesNotExistAndResolversThatDoNotAnswer(t *testing.T) {
	if _, err := lookup(t, Resolver{Name: "x", X: &zone{rcode: dnsmessage.RCodeNameError}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("NXDOMAIN: %v", err)
	}
	if _, err := lookup(t, Resolver{Name: "x", X: &zone{fail: errors.New("down")}}, Resolver{Name: "y", X: &zone{rcode: dnsmessage.RCodeRefused}}); !errors.Is(err, ErrUnavailable) {
		t.Errorf("nobody answered: %v", err)
	}
	// A name that exists but has no records of these types is an answer, not an error.
	r, err := lookup(t, Resolver{Name: "x", X: &zone{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range r.Sections {
		if s.Failed || len(s.Records) != 0 || s.Records == nil {
			t.Errorf("%+v", s)
		}
	}
	if r.DNSSEC {
		t.Error("no AD flag, no DNSSEC")
	}
}

func TestLongAndManyRecordsAreCapped(t *testing.T) {
	long := strings.Repeat("k", 255) // the most one TXT string can hold; five of them make one 1,275-character value
	z := &zone{build: map[dnsmessage.Type]func(*dnsmessage.Builder) error{
		dnsmessage.TypeTXT: func(b *dnsmessage.Builder) error {
			return b.TXTResource(hdr("example.com.", 60), dnsmessage.TXTResource{TXT: []string{long, long, long, long, long}})
		},
		dnsmessage.TypeA: func(b *dnsmessage.Builder) error {
			for i := 0; i < MaxRecords+7; i++ {
				if err := b.AResource(hdr("example.com.", 60), dnsmessage.AResource{A: [4]byte{93, 184, byte(i / 256), byte(i)}}); err != nil {
					return err
				}
			}
			return nil
		},
	}}
	r, err := lookup(t, Resolver{Name: "x", X: z})
	if err != nil {
		t.Fatal(err)
	}
	if a := section(t, r, "A"); len(a.Records) != MaxRecords || a.More != 7 {
		t.Errorf("A: %d records, %d more", len(a.Records), a.More)
	}
	if v := section(t, r, "TXT").Records[0].Value; len([]rune(v)) != MaxValue+1 || !strings.HasSuffix(v, "…") {
		t.Errorf("TXT is %d characters", len([]rune(v)))
	}
}

// The public tool cuts long answers; TXT must not, because a record that was cut off would look missing or broken.
func TestTXTReturnsEveryRecordInFull(t *testing.T) {
	spf := "v=spf1 " + strings.Repeat("ip4:192.0.2.1 ", 110) + "-all"
	z := &zone{build: map[dnsmessage.Type]func(*dnsmessage.Builder) error{
		dnsmessage.TypeTXT: func(b *dnsmessage.Builder) error {
			for i := range 59 {
				if err := b.TXTResource(hdr("example.com.", 60), dnsmessage.TXTResource{TXT: []string{fmt.Sprintf("a-verification=%d", i)}}); err != nil {
					return err
				}
			}
			var parts []string
			for rest := spf; rest != ""; {
				n := min(255, len(rest))
				parts, rest = append(parts, rest[:n]), rest[n:]
			}
			return b.TXTResource(hdr("example.com.", 60), dnsmessage.TXTResource{TXT: parts})
		},
	}}
	values, exists, err := New([]Resolver{{Name: "x", X: z}}).TXT(context.Background(), "example.com")
	if err != nil || !exists || len(values) != 60 {
		t.Fatalf("%d values, exists %v, %v", len(values), exists, err)
	}
	if !slices.Contains(values, spf) {
		t.Error("the long record was changed or cut off")
	}
	if len(z.asked) != 1 || z.asked[0].Type != dnsmessage.TypeTXT {
		t.Errorf("asked %v", z.asked)
	}
}

func TestTXTTellsAMissingNameFromAFailedLookup(t *testing.T) {
	missing := New([]Resolver{{Name: "x", X: &zone{rcode: dnsmessage.RCodeNameError}}})
	if values, exists, err := missing.TXT(context.Background(), "_dmarc.example.com"); err != nil || exists || len(values) != 0 {
		t.Errorf("NXDOMAIN: %v %v %v", values, exists, err)
	}
	empty := New([]Resolver{{Name: "x", X: &zone{}}})
	if values, exists, err := empty.TXT(context.Background(), "example.com"); err != nil || !exists || len(values) != 0 {
		t.Errorf("no TXT records: %v %v %v", values, exists, err)
	}
	down := &zone{fail: errors.New("connection refused")}
	if _, _, err := New([]Resolver{{Name: "x", X: down}, {Name: "y", X: down}}).TXT(context.Background(), "example.com"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("no resolver answered: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := empty.TXT(ctx, "example.com"); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
}

func TestOnlyPublicNamesAreLookedUp(t *testing.T) {
	s := New([]Resolver{{Name: "x", X: example()}})
	for _, in := range []string{"", "localhost", "10.0.0.1", "printer.local", "intranet", "service.internal", "example._tcp"} {
		var invalid *InvalidHostError
		if _, err := s.Inspect(context.Background(), in); !errors.As(err, &invalid) {
			t.Errorf("%q: %v", in, err)
		}
	}
	// Underscored labels are how DMARC, DKIM and SRV records are named, so they are allowed before the last label.
	if r, err := s.Inspect(context.Background(), "_dmarc.example.com"); err != nil || r.Host != "_dmarc.example.com" {
		t.Errorf("%+v %v", r, err)
	}
}

func TestAnswersAreReusedBriefly(t *testing.T) {
	z := example()
	s := New([]Resolver{{Name: "x", X: z}})
	for i := 0; i < 3; i++ {
		if _, err := s.Inspect(context.Background(), "example.com"); err != nil {
			t.Fatal(err)
		}
	}
	if len(z.asked) != len(Types) {
		t.Errorf("three lookups within the cache time cost one set of queries, not %d queries", len(z.asked))
	}
}

func TestAVisitorWhoLeavesCancelsTheLookup(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := New([]Resolver{{Name: "x", X: example()}}).Inspect(ctx, "example.com"); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}

func TestCAARecordsThatCannotBeReadAreSkipped(t *testing.T) {
	for _, d := range [][]byte{nil, {0}, {0, 0}, {0, 9, 'i'}} {
		if _, ok := caa(d); ok {
			t.Errorf("%v read as a CAA record", d)
		}
	}
	if v, ok := caa(append([]byte{128, 5}, "iodefmailto:security@example.com"...)); !ok || v != `128 iodef "mailto:security@example.com"` {
		t.Errorf("%q %v", v, ok)
	}
}
