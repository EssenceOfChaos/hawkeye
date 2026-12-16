package dnslookup

import (
	"context"
	"os"
	"testing"
)

// DNSLOOKUP_LIVE=1 go test ./internal/dnslookup -run Live -v
//
// Asks the real public resolvers (Cloudflare, then Google) about real names.
func TestLiveLookups(t *testing.T) {
	if os.Getenv("DNSLOOKUP_LIVE") == "" {
		t.Skip("set DNSLOOKUP_LIVE=1 to ask the real public resolvers")
	}
	s := New(PublicResolvers())
	r, err := s.Inspect(context.Background(), "cloudflare.com")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", r)
	if !r.DNSSEC || len(r.Resolvers) == 0 {
		t.Errorf("cloudflare.com is signed: %+v", r)
	}
	for _, typ := range []string{"A", "AAAA", "MX", "NS", "TXT", "SOA", "CAA"} {
		for _, sec := range r.Sections {
			if sec.Type == typ && (sec.Failed || len(sec.Records) == 0) {
				t.Errorf("%s: %+v", typ, sec)
			}
		}
	}
	if _, err := s.Inspect(context.Background(), "this-name-does-not-exist-hawkeye-test.com"); err != ErrNotFound {
		t.Errorf("a name that does not exist: %v", err)
	}
	// A name with only a CNAME: the alias shows in its own section, the addresses it leads to under A.
	r, err = s.Inspect(context.Background(), "www.github.com")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", r)
}
