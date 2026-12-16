package headercheck

import (
	"context"
	"os"
	"testing"

	"hawkeye/internal/safehttp"
)

// TestLive reads real sites' headers. Opt-in: HEADERCHECK_LIVE=1 go test ./internal/headercheck -run Live -v
func TestLive(t *testing.T) {
	if os.Getenv("HEADERCHECK_LIVE") == "" {
		t.Skip("set HEADERCHECK_LIVE=1 to check real sites")
	}
	s := New(safehttp.Config{})
	for _, host := range []string{"github.com", "example.com", "www.google.com", "hawkeye.observer"} {
		r, err := s.Inspect(context.Background(), host)
		if err != nil {
			t.Errorf("%s: %v", host, err)
			continue
		}
		t.Logf("%s: grade %s, status %d, https %v, final %q, %d headers, %d cookies", host, r.Grade, r.StatusCode, r.HTTPS, r.FinalURL, len(r.Headers), len(r.Cookies))
		for _, f := range r.Findings {
			t.Logf("  %-20s %-4s %s", f.ID, f.Result, f.Value)
		}
		if r.Grade == "" || len(r.Findings) < 8 {
			t.Errorf("%s: %+v", host, r)
		}
	}
}
