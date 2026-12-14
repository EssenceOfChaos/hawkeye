package uptimerobot

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

const testKey = "ur-test-key-do-not-log-1234"

// fixture returns a Step 0 response from testdata.
func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// testClient points a client at srv and records its sleeps instead of waiting.
func testClient(t *testing.T, srv *httptest.Server) (*Client, *[]time.Duration) {
	t.Helper()
	c := newClient(srv.URL, testKey, srv.Client())
	var slept []time.Duration
	c.sleep = func(_ context.Context, d time.Duration) error {
		slept = append(slept, d)
		return nil
	}
	return c, &slept
}

func respond(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func TestReadOnlyKeyIsRecognized(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"read-only key", 401, fixture(t, "write_with_read_only_key_401.json"), nil},
		{"a key that can write", 404, `{"code":"000-404","message":"Monitor not found"}`, ErrKeyCanWrite},
		{"a wrong key", 401, `{"code":"002-001","message":"Invalid API key"}`, ErrKeyInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPatch || r.URL.Path != "/monitors/1" || r.Header.Get("Authorization") != "Bearer "+testKey {
					t.Errorf("request: %s %s %q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
				}
				respond(w, tc.status, tc.body)
			}))
			defer srv.Close()
			c, _ := testClient(t, srv)
			if err := c.CheckReadOnly(context.Background()); !errors.Is(err, tc.want) && !(tc.want == nil && err == nil) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestRateLimitWaitsThenRetries(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("x-ratelimit-reset", "3")
			respond(w, 429, `{"code":"000-429","message":"Too many requests"}`)
			return
		}
		respond(w, 200, fixture(t, "user_me.json"))
	}))
	defer srv.Close()
	c, slept := testClient(t, srv)
	var u User
	if err := c.get(context.Background(), "/user/me", &u); err != nil {
		t.Fatal(err)
	}
	if len(*slept) != 1 || (*slept)[0] != 3*time.Second || u.MonitorLimit != 50 {
		t.Fatalf("slept %v, user %+v", *slept, u)
	}
}

func TestRateLimitGivesUpAfterAMinute(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("x-ratelimit-reset", "45")
		respond(w, 429, `{}`)
	}))
	defer srv.Close()
	c, slept := testClient(t, srv)
	err := c.get(context.Background(), "/user/me", &User{})
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("got %v", err)
	}
	if want := []time.Duration{45 * time.Second, 15 * time.Second}; len(*slept) != 2 || (*slept)[0] != want[0] || (*slept)[1] != want[1] {
		t.Fatalf("slept %v, want %v", *slept, want)
	}
}

func TestOversizedBodyIsRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":"`+strings.Repeat("x", 20<<20)+`"}`)
	}))
	defer srv.Close()
	c, _ := testClient(t, srv)
	if err := c.get(context.Background(), "/monitors", &struct{ Data string }{}); !errors.Is(err, errTooLarge) {
		t.Fatalf("got %v", err)
	}
}

func TestTheKeyNeverAppearsInErrors(t *testing.T) {
	for _, status := range []int{400, 401, 403, 404, 429, 500} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			respond(w, status, `{"code":"x","message":"`+r.Header.Get("Authorization")+`"}`)
		}))
		c, _ := testClient(t, srv)
		for _, err := range []error{c.get(context.Background(), "/monitors", &struct{}{}), c.CheckReadOnly(context.Background())} {
			if err != nil && strings.Contains(err.Error(), testKey) {
				t.Errorf("HTTP %d: the key is in %q", status, err)
			}
		}
		srv.Close()
	}
	// A request that never reaches the server.
	c := newClient("http://127.0.0.1:1", testKey, http.DefaultClient)
	if err := c.get(context.Background(), "/monitors", &struct{}{}); err == nil || strings.Contains(err.Error(), testKey) {
		t.Errorf("unreachable: %v", err)
	}
}
