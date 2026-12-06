package clientlinks

import (
	"crypto/sha256"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestTokensAreRandomURLSafeAndHashed(t *testing.T) {
	a, ha, err := newToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := newToken()
	if a == b || !ValidToken(a) || !ValidToken(b) {
		t.Fatalf("tokens %q %q", a, b)
	}
	if sum := sha256.Sum256([]byte(a)); string(ha) != string(sum[:]) || string(Hash(a)) != string(sum[:]) {
		t.Fatal("the stored hash isn't the token's SHA-256")
	}
	for _, bad := range []string{"", "short", strings.Repeat("a", 23), strings.Repeat("a", 21) + "/", strings.Repeat("a", 21) + "="} {
		if ValidToken(bad) {
			t.Errorf("%q looks like a token", bad)
		}
	}
}

func TestAnExpiryLeftOutDiffersFromOneSentAsNull(t *testing.T) {
	var left, null, set Update
	for raw, u := range map[string]*Update{`{"name":"x"}`: &left, `{"expires_at":null}`: &null, `{"expires_at":"2027-01-02T03:04:05Z"}`: &set} {
		if err := json.Unmarshal([]byte(raw), u); err != nil {
			t.Fatal(err)
		}
	}
	if left.ExpiresAt.Set || !null.ExpiresAt.Set || null.ExpiresAt.Value != nil || !set.ExpiresAt.Set || set.ExpiresAt.Value.Year() != 2027 {
		t.Fatalf("left %+v null %+v set %+v", left.ExpiresAt, null.ExpiresAt, set.ExpiresAt)
	}
}

func TestValidateTrimsTheNameAndWantsAFutureExpiry(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	s := &Service{now: func() time.Time { return now }}
	if n, err := s.validate("  Acme \n Corp ", nil); err != nil || n != "Acme Corp" {
		t.Fatalf("%q %v", n, err)
	}
	past, future := now.Add(-time.Minute), now.Add(time.Hour)
	for _, c := range []struct {
		name    string
		expires *time.Time
	}{{"", nil}, {strings.Repeat("x", 101), nil}, {"Acme", &past}} {
		if _, err := s.validate(c.name, c.expires); err == nil {
			t.Errorf("%q %v accepted", c.name, c.expires)
		}
	}
	if _, err := s.validate("Acme", &future); err != nil {
		t.Fatal(err)
	}
}

func TestCausesAreFixedWordsNeverTheSummary(t *testing.T) {
	for _, c := range []struct{ category, summary, want string }{
		{"http_status", "Received HTTP 503 from https://secret.example.com/", "Server error (503)"},
		{"http_status", "Received HTTP 404", "Client error (404)"},
		{"http_status", "Received HTTP 302", "Unexpected status (302)"},
		{"http_status", "", "Unexpected status"},
		{"timeout", "Timed out after 10s connecting to 203.0.113.7", "Timed out"},
		{"missed_ping", "No ping since 2026-12-01 03:00 UTC", "Missed run"},
		{"run_too_long", "Started at ...", "Run didn’t finish in time"},
		{"something_new", "secret", ""},
	} {
		if got := CauseWords(c.category, c.summary); got != c.want {
			t.Errorf("%s %q: %q, want %q", c.category, c.summary, got, c.want)
		}
	}
}
