package domaincheck

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"hawkeye/internal/domains"
	"hawkeye/internal/safehttp"
)

// DOMAINCHECK_LIVE=1 go test ./internal/domaincheck -run Live -v
//
// Asks real registries (over RDAP, and WHOIS where needed) about real domains.
func TestLiveRegistrations(t *testing.T) {
	if os.Getenv("DOMAINCHECK_LIVE") == "" {
		t.Skip("set DOMAINCHECK_LIVE=1 to ask real registries")
	}
	s := New(domains.NewRDAP(safehttp.New(safehttp.Config{}, 20*time.Second)), domains.NewWHOIS())
	for _, name := range []string{"www.google.com", "wikipedia.org", "bbc.co.uk"} {
		r, err := s.Inspect(context.Background(), name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		t.Logf("%s: %+v", name, r)
	}
	// .de has no RDAP service and its WHOIS publishes no expiry date: the registry's own reason is the answer.
	var un *UnavailableError
	if _, err := s.Inspect(context.Background(), "denic.de"); !errors.As(err, &un) {
		t.Errorf("denic.de: %v", err)
	}
	if _, err := s.Inspect(context.Background(), "this-name-is-not-registered-hawkeye-test.com"); !errors.Is(err, ErrNotRegistered) {
		t.Errorf("an unregistered name: %v", err)
	}
}
