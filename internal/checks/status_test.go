package checks

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func statusServer(t *testing.T, code int) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }))
	t.Cleanup(srv.Close)
	return srv
}

func TestParseStatusCodes(t *testing.T) {
	cases := []struct {
		in   []string
		want StatusCodes
		bad  string
	}{
		{nil, nil, ""},
		{[]string{}, nil, ""},
		{[]string{" 200 "}, StatusCodes{"200"}, ""},
		{[]string{"401", "200", "200"}, StatusCodes{"200", "401"}, ""},        // sorted, duplicates dropped
		{[]string{"2XX", "401", "3xx"}, StatusCodes{"2xx", "3xx", "401"}, ""}, // classes first, lower case
		{[]string{"2xx", "204"}, StatusCodes{"2xx"}, ""},                      // a code its class already covers adds nothing
		{[]string{""}, nil, "must be a status code from 100 to 599, or a class such as 2xx"},
		{[]string{"99"}, nil, "must be a status code from 100 to 599, or a class such as 2xx"},
		{[]string{"600"}, nil, "must be a status code from 100 to 599, or a class such as 2xx"},
		{[]string{"6xx"}, nil, "must be a status code from 100 to 599, or a class such as 2xx"},
		{[]string{"2x"}, nil, "must be a status code from 100 to 599, or a class such as 2xx"},
		{[]string{"20x"}, nil, "must be a status code from 100 to 599, or a class such as 2xx"},
		{[]string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"}, nil, "must be at most 10 codes"},
	}
	for _, c := range cases {
		got, bad := ParseStatusCodes(c.in)
		if bad != c.bad || (c.bad == "" && !slices.Equal(got, c.want)) {
			t.Errorf("ParseStatusCodes(%q) = %q, %q; want %q, %q", c.in, got, bad, c.want, c.bad)
		}
	}
}

func TestStatusCodesMatch(t *testing.T) {
	var none StatusCodes
	for code, want := range map[int]bool{200: true, 301: true, 399: true, 400: false, 503: false} {
		if none.Match(code) != want {
			t.Errorf("default rule, %d: got %v", code, !want) // no list: anything below 400 is up, as before
		}
	}
	set := StatusCodes{"2xx", "401"}
	for code, want := range map[int]bool{200: true, 204: true, 299: true, 301: false, 401: true, 403: false} {
		if set.Match(code) != want {
			t.Errorf("%v, %d: got %v", set, code, !want)
		}
	}
}

func TestStatusCodesWords(t *testing.T) {
	for _, c := range []struct {
		set  StatusCodes
		want string
	}{
		{StatusCodes{"200"}, "200"},
		{StatusCodes{"200", "401"}, "200 or 401"},
		{StatusCodes{"2xx", "401", "403"}, "2xx, 401 or 403"},
	} {
		if got := c.set.Words(); got != c.want {
			t.Errorf("%v: got %q, want %q", c.set, got, c.want)
		}
	}
}

func TestStatusCodesSingle(t *testing.T) {
	// The one-code column older readers use: set only for exactly one exact code.
	if s := (StatusCodes{"404"}).Single(); s == nil || *s != 404 {
		t.Fatalf("got %v", s)
	}
	for _, set := range []StatusCodes{nil, {"200", "401"}, {"2xx"}} {
		if s := set.Single(); s != nil {
			t.Errorf("%v: got %d, want none", set, *s)
		}
	}
	if got := StatusCodesFrom(intp(201), nil); !slices.Equal(got, StatusCodes{"201"}) {
		t.Errorf("from the old column: %v", got)
	}
	if got := StatusCodesFrom(intp(201), []string{"2xx", "404"}); !slices.Equal(got, StatusCodes{"2xx", "404"}) {
		t.Errorf("the list wins over the old column: %v", got)
	}
	if got := StatusCodesFrom(nil, nil); got != nil {
		t.Errorf("neither: %v", got)
	}
}

func TestExpectedStatusCodes(t *testing.T) {
	srv := statusServer(t, 401)
	if r := check(t, loopbackCfg(), Target{URL: srv.URL, ExpectedStatus: StatusCodes{"2xx", "401"}}); !r.Success {
		t.Fatalf("401 is accepted: %+v", r)
	}
	r := check(t, loopbackCfg(), Target{URL: srv.URL, ExpectedStatus: StatusCodes{"200", "204"}})
	if r.Success || r.ErrorCategory != CatHTTPStatus || r.ErrorSummary != "Received HTTP 401, expected 200 or 204" {
		t.Fatalf("%+v", r)
	}
}

func TestStatusCodesJSON(t *testing.T) {
	for _, c := range []struct {
		in   StatusCodes
		want string
	}{{nil, `[]`}, {StatusCodes{"2xx", "401"}, `["2xx","401"]`}} {
		b, err := json.Marshal(c.in)
		if err != nil || string(b) != c.want {
			t.Errorf("%v: %s %v", c.in, b, err)
		}
	}
}
