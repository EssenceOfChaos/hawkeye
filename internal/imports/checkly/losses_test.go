package checkly

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"hawkeye/internal/imports"
)

func TestLocationsThatBecomeOneAreNoted(t *testing.T) {
	for _, tc := range []struct {
		from []string
		says string // "" when nothing is lost
	}{
		{[]string{"eu-west-1", "eu-west-2", "eu-central-1"}, "one location in place of Ireland, London and Frankfurt"},
		{[]string{"us-east-1", "us-east-2"}, "one location in place of N. Virginia and Ohio"},
		{[]string{"us-east-1", "eu-west-1"}, ""},
		{[]string{"eu-west-1", "eu-west-1"}, ""},
	} {
		it, _, _ := mapOne(t, proPlan, plain(func(c *Check) { c.Locations = tc.from }))
		if got := changed(it, "in place of"); got != (tc.says != "") || got && !changed(it, tc.says) {
			t.Errorf("%v: %+v", tc.from, it.Changes)
		}
	}
}

func TestAWebsiteInsteadSaysWhatItLoses(t *testing.T) {
	it, _, _ := mapOne(t, proPlan, recorded(t, "ssl", nil))
	if !changed(it, "TLS version") {
		t.Errorf("SSL rules dropped without a word: %+v", it.Changes)
	}
	it, p, _ := mapOne(t, proPlan, recorded(t, "ssl", func(c *Check) {
		c.Request.SSLConfig.SecurityBaseline, c.Request.SSLConfig.SkipChainValidation = nil, true
	}))
	noted := slices.ContainsFunc(p.Notes, func(n imports.Note) bool {
		return n.Reason == imports.ReasonSSLErrorsIgnored && slices.Contains(n.About, it.Ref)
	})
	if changed(it, "TLS version") || !noted {
		t.Errorf("skipped validation: %+v, notes %+v", it.Changes, p.Notes)
	}
	it, _, _ = mapOne(t, proPlan, recorded(t, "tcp", func(c *Check) {
		c.Request.Port, c.Request.Data, c.MaxResponseTime, c.DegradedTime = 443, "PING", 5000, 3000
	}))
	if !changed(it, "response time limits don't move") || !changed(it, "doesn't send the data") {
		t.Errorf("TCP on 443: %+v", it.Changes)
	}
}

func TestNamesThatHoldCredentials(t *testing.T) {
	for _, n := range []string{"authToken", "sig", "clientSecret", "accessKey", "pwd", "subscriptionKey", "auth", "X-Auth", "X-Authorization", "apiSecret",
		"APIToken", "signature", "X-API-Key", "client_secret", "Ocp-Apim-Subscription-Key", "Cookie", "passwd", "jwt",
		"sessiontoken", "refreshtoken", "secretkey", "privatekey", "subscriptionkey", "X-Sessiontoken", "userpassword", "xapikey"} {
		if !namesCredential(n) {
			t.Errorf("%s would be shown", n)
		}
	}
	for _, n := range []string{"Accept", "Content-Type", "X-Request-Id", "page", "author", "design", "keyboard", "X-Tenant", "q", "authority", "monkey", "secretary"} {
		if namesCredential(n) {
			t.Errorf("%s would be left out", n)
		}
	}
	c := plain(func(c *Check) {
		c.Request.URL = "https://example.com/?authToken=sentinel&sig=sentinel"
		c.Request.QueryParameters = []KeyValue{{Key: "subscriptionKey", Value: "sentinel"}}
		c.Request.Headers = []KeyValue{{Key: "X-Auth", Value: "sentinel"}, {Key: "apiSecret", Value: "sentinel"}}
	})
	_, p, _ := mapOne(t, proPlan, c)
	if b, _ := json.Marshal(p); strings.Contains(string(b), "sentinel") {
		t.Errorf("shown: %s", b)
	}
}

func TestAnImportWideWindowSaysSo(t *testing.T) {
	items, _, _ := mapOthers(t, &Account{Maintenance: []MaintenanceWindow{{ID: 1, Name: "All", PauseAllChecks: true, StartsAt: "2027-01-04T02:00:00Z", EndsAt: "2027-01-04T03:00:00Z"}}})
	if it := items["ck:maintenance:1"]; !changed(it, "every monitor in HawkEye") {
		t.Errorf("%+v", it)
	}
}

// PostgreSQL can't store a NUL in JSON, so one check holding it would fail the whole import.
func TestACheckWithANULIsLeftOut(t *testing.T) {
	const nul = `[{"id":"a","name":"Bad","checkType":"API","activated":true,"request":{"method":"POST","url":"https://example.com","body":"a\u0000b"}},
		{"id":"b","name":"Escaped","checkType":"API","activated":true,"request":{"method":"POST","url":"https://example.com","body":"a\\u0000b"}}]`
	f := newFake(t, map[string]answer{"/v1/checks": {200, nul}})
	a, err := NewAt(f.URL, testKey, f.Client()).Fetch(t.Context(), testAccount)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Checks) != 1 || a.Checks[0].ID != "b" || len(a.Unreadable) != 1 {
		t.Errorf("%d checks, unreadable %v", len(a.Checks), a.Unreadable)
	}
}

func TestAKeyThatReadsChecksIsEnough(t *testing.T) {
	for _, status := range []int{401, 402, 403, 404} {
		answers := map[string]answer{}
		for _, p := range []string{"/v1/accounts/me", "/v1/check-groups", "/v1/variables", "/v1/alert-channels", "/v1/maintenance-windows", "/v1/status-pages"} {
			answers[p] = answer{status, `{}`}
		}
		f := newFake(t, answers)
		a, err := NewAt(f.URL, testKey, f.Client()).Fetch(t.Context(), testAccount)
		if err != nil || len(a.Checks) == 0 || len(a.Refused) != 6 {
			t.Errorf("%d: %v, %+v", status, err, a)
		}
	}
	f := newFake(t, map[string]answer{"/v1/checks": {401, `{}`}})
	if _, err := NewAt(f.URL, testKey, f.Client()).Fetch(t.Context(), testAccount); !errors.Is(err, ErrKeyInvalid) {
		t.Errorf("checks refused: %v", err)
	}
}

// Waiting past the request's own deadline could only end in a timeout.
func TestARateLimitPastTheDeadlineIsSaidAtOnce(t *testing.T) {
	c := NewAt("http://checkly.test", testKey, &http.Client{Transport: roundTrip(func(*http.Request) *http.Response {
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {"50"}}, Body: http.NoBody}
	})})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	start := time.Now()
	if _, err := c.Accounts(ctx); !errors.Is(err, ErrRateLimited) || time.Since(start) > 2*time.Second {
		t.Errorf("%v after %s", err, time.Since(start))
	}
}

type roundTrip func(*http.Request) *http.Response

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

// Only the locations the plan leaves are described: one dropped for the plan isn't checked from at all.
func TestADroppedLocationIsNotSaidToBeChecked(t *testing.T) {
	one := proPlan
	one.MaxRegions = 1
	it, _, _ := mapOne(t, one, plain(func(c *Check) { c.Locations = []string{"us-east-1", "eu-west-1", "eu-west-2"} }))
	if changed(it, "in place of") || !changed(it, "Checked from 1 location, the most your plan has, not 2.") {
		t.Errorf("%+v", it.Changes)
	}
	it, _, _ = mapOne(t, one, plain(func(c *Check) { c.Locations = []string{"eu-west-1", "eu-west-2", "us-east-1"} }))
	if !changed(it, "one location in place of Ireland and London") {
		t.Errorf("the location kept: %+v", it.Changes)
	}
}
