package checkly

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRateLimitWaitsThenRetries(t *testing.T) {
	for header, want := range map[string]time.Duration{"3": 3 * time.Second, "": 10 * time.Second, "soon": 10 * time.Second} {
		calls := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if calls++; calls == 1 {
				if header != "" {
					w.Header().Set("Retry-After", header)
				}
				respond(w, 429, `{"statusCode":429}`)
				return
			}
			respond(w, 200, fixture(t, "accounts.json"))
		}))
		c, slept := testClient(t, srv)
		got, err := c.Accounts(t.Context())
		if err != nil || len(got) != 1 || len(*slept) != 1 || (*slept)[0] != want {
			t.Errorf("Retry-After %q: %v, %v, slept %v", header, got, err, *slept)
		}
		srv.Close()
	}
}

func TestRateLimitGivesUpAfterAMinute(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "45")
		respond(w, 429, `{}`)
	}))
	defer srv.Close()
	c, slept := testClient(t, srv)
	if _, err := c.Accounts(t.Context()); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("got %v", err)
	}
	if len(*slept) != 2 || (*slept)[0] != 45*time.Second || (*slept)[1] != 15*time.Second {
		t.Fatalf("slept %v", *slept)
	}
}

func TestAWrongKeyIsSaidPlainly(t *testing.T) {
	f := newFake(t, map[string]answer{"/v1/accounts": {401, fixture(t, "error_401.json")}})
	c, _ := testClient(t, f.Server)
	if _, err := c.Accounts(t.Context()); !errors.Is(err, ErrKeyInvalid) {
		t.Errorf("got %v", err)
	}
}

func TestRedirectsAreRefused(t *testing.T) {
	reached := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	}))
	defer srv.Close()
	c, _ := testClient(t, srv)
	var apiErr *APIError
	if _, err := c.Accounts(t.Context()); !errors.As(err, &apiErr) || apiErr.Status != http.StatusFound || reached {
		t.Errorf("got %v, followed %v", err, reached)
	}
}

func TestOversizedBodyIsRefused(t *testing.T) {
	f := newFake(t, map[string]answer{"/v1/accounts": {200, `["` + strings.Repeat("x", 17<<20) + `"]`}})
	c, _ := testClient(t, f.Server)
	if _, err := c.Accounts(t.Context()); !errors.Is(err, errTooLarge) {
		t.Errorf("got %v", err)
	}
}

func TestTheKeyNeverAppearsInErrors(t *testing.T) {
	for _, status := range []int{200, 400, 401, 403, 404, 429, 500} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			respond(w, status, `{"message":"`+r.Header.Get("Authorization")+`"}`)
		}))
		c, _ := testClient(t, srv)
		if _, err := c.Accounts(t.Context()); err == nil || strings.Contains(err.Error(), testKey) {
			t.Errorf("HTTP %d: %v", status, err)
		}
		srv.Close()
	}
	c := NewAt("http://127.0.0.1:1", testKey, http.DefaultClient)
	if _, err := c.Fetch(context.Background(), testAccount); err == nil || strings.Contains(err.Error(), testKey) {
		t.Errorf("unreachable: %v", err)
	}
}
