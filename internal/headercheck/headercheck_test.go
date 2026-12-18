package headercheck

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"

	"hawkeye/internal/safehttp"
)

func headers(kv ...string) http.Header {
	h := http.Header{}
	for i := 0; i < len(kv); i += 2 {
		h.Add(kv[i], kv[i+1])
	}
	return h
}

func find(t *testing.T, fs []Finding, id string) Finding {
	t.Helper()
	for _, f := range fs {
		if f.ID == id {
			return f
		}
	}
	t.Fatalf("no %s finding in %+v", id, fs)
	return Finding{}
}

var redirectOK = Finding{ID: IDHTTPSRedirect, Result: Pass}

var strong = []string{
	"Strict-Transport-Security", "max-age=63072000; includeSubDomains; preload",
	"Content-Security-Policy", "default-src 'self'; script-src 'self' 'nonce-abc'; frame-ancestors 'none'",
	"X-Content-Type-Options", "nosniff",
	"Referrer-Policy", "strict-origin-when-cross-origin",
	"Permissions-Policy", "camera=(), microphone=()",
}

func TestAStrongSiteGetsAPlus(t *testing.T) {
	fs, _ := Analyze(headers(strong...), true, redirectOK)
	for _, id := range graded {
		if f := find(t, fs, id); f.Result != Pass || !f.Graded {
			t.Errorf("%s: %+v", id, f)
		}
	}
	if g := Grade(fs, true); g != "A+" {
		t.Fatalf("grade %s", g)
	}
	// The same headers without the http redirect: A, not A+.
	fs, _ = Analyze(headers(strong...), true, Finding{ID: IDHTTPSRedirect, Result: Fail})
	if g := Grade(fs, true); g != "A" {
		t.Fatalf("without the redirect: %s", g)
	}
	// Frame protection comes from frame-ancestors here.
	if f := find(t, fs, IDFrame); !strings.Contains(f.Header, "frame-ancestors") || f.Value != "'none'" {
		t.Errorf("frame: %+v", f)
	}
}

func TestNothingSetIsF(t *testing.T) {
	fs, cookies := Analyze(http.Header{}, true, redirectOK)
	if g := Grade(fs, true); g != "F" {
		t.Fatalf("grade %s", g)
	}
	for id, want := range map[string]string{IDHSTS: Fail, IDCSP: Fail, IDContentTypeOptions: Fail, IDFrame: Fail, IDReferrerPolicy: Warn,
		IDPermissionsPolicy: Warn, IDCOOP: Info} {
		if f := find(t, fs, id); f.Result != want || f.Detail == "" {
			t.Errorf("%s: %+v", id, f)
		}
	}
	if cookies != nil {
		t.Errorf("cookies %v", cookies)
	}
	for _, f := range fs {
		if f.ID == IDServerInfo || f.ID == IDXSSProtection || f.ID == IDCookies {
			t.Errorf("unexpected %s", f.ID)
		}
	}
}

func TestGrades(t *testing.T) {
	// Four passes (HSTS, CSP, nosniff, and frame-ancestors in the CSP) and two missing low-risk headers (½ each): B.
	fs, _ := Analyze(headers(strong[:6]...), true, redirectOK)
	if g := Grade(fs, true); g != "B" {
		t.Errorf("4 + ½ + ½: %s", g)
	}
	// HSTS and nosniff only: 2 + ½ + ½ = 3 → D.
	fs, _ = Analyze(headers("Strict-Transport-Security", "max-age=31536000", "X-Content-Type-Options", "nosniff"), true, redirectOK)
	if g := Grade(fs, true); g != "D" {
		t.Errorf("3: %s", g)
	}
	// A site served only over plain http is F whatever it sends.
	fs, _ = Analyze(headers(strong...), false, Finding{ID: IDHTTPSRedirect, Result: Fail})
	if g := Grade(fs, false); g != "F" || find(t, fs, IDHSTS).Result != Fail {
		t.Errorf("plain http: %s", g)
	}
}

func TestHSTS(t *testing.T) {
	for v, want := range map[string]string{
		"max-age=31536000":                      Pass,
		`max-age="63072000"; includeSubDomains`: Pass,
		"max-age=86400":                         Warn,
		"max-age=0":                             Fail,
		"includeSubDomains":                     Fail,
		"max-age=abc":                           Fail,
	} {
		f := hsts(headers("Strict-Transport-Security", v), true)
		if f.Result != want {
			t.Errorf("%q: %s (%s)", v, f.Result, f.Detail)
		}
	}
	if f := hsts(headers("Strict-Transport-Security", "max-age=86400"), true); !strings.Contains(f.Detail, "1 day") {
		t.Errorf("detail %q", f.Detail)
	}
	if f := hsts(headers("Strict-Transport-Security", "max-age=31536000"), true); !strings.Contains(f.Detail, "includeSubDomains") {
		t.Errorf("suggests includeSubDomains: %q", f.Detail)
	}
}

func TestCSP(t *testing.T) {
	for v, want := range map[string]string{
		"default-src 'self'":                                                 Pass,
		"script-src 'self' 'unsafe-inline'":                                  Warn,
		"script-src 'self' 'unsafe-inline' 'nonce-r4nd0m'":                   Pass, // browsers ignore unsafe-inline when a nonce is present
		"script-src 'strict-dynamic' 'unsafe-inline' https:":                 Warn, // without a nonce, strict-dynamic doesn't apply
		"script-src 'nonce-x' 'strict-dynamic' 'unsafe-inline' https: http:": Pass, // the fallbacks are ignored
		"script-src 'self' http:":                                            Warn,
		"script-src 'self' 'unsafe-eval'":                                    Warn,
		"default-src *":                                                      Warn,
		"upgrade-insecure-requests":                                          Warn,
		"default-src 'none'; script-src 'self'; img-src data:":               Pass, // data: in img-src is fine
	} {
		if f := csp(headers("Content-Security-Policy", v)); f.Result != want {
			t.Errorf("%q: %s (%s)", v, f.Result, f.Detail)
		}
	}
	f := csp(headers("Content-Security-Policy-Report-Only", "default-src 'self'"))
	if f.Result != Warn || f.Header != "Content-Security-Policy-Report-Only" {
		t.Errorf("report-only: %+v", f)
	}
}

func TestFrameReferrerAndContentType(t *testing.T) {
	for v, want := range map[string]string{"DENY": Pass, "sameorigin": Pass, "ALLOW-FROM https://a.example": Warn, "yes": Fail} {
		if f := frame(headers("X-Frame-Options", v)); f.Result != want {
			t.Errorf("X-Frame-Options %q: %s", v, f.Result)
		}
	}
	if f := frame(headers("Content-Security-Policy", "frame-ancestors *", "X-Frame-Options", "DENY")); f.Result != Fail {
		t.Errorf("frame-ancestors * wins over X-Frame-Options: %s", f.Result)
	}
	for v, want := range map[string]string{"no-referrer": Pass, "unsafe-url": Warn, "no-referrer, unsafe-url": Warn,
		"unsafe-url, strict-origin-when-cross-origin": Pass, "bogus": Fail, "no-referrer-when-downgrade": Warn} {
		if f := referrerPolicy(headers("Referrer-Policy", v)); f.Result != want {
			t.Errorf("Referrer-Policy %q: %s", v, f.Result)
		}
	}
	if f := contentTypeOptions(headers("X-Content-Type-Options", "NoSniff")); f.Result != Pass {
		t.Errorf("case: %s", f.Result)
	}
	if f := contentTypeOptions(headers("X-Content-Type-Options", "sniff-away")); f.Result != Fail {
		t.Errorf("wrong value: %s", f.Result)
	}
}

func TestServerInfoAndXSSProtection(t *testing.T) {
	fs, _ := Analyze(headers("Server", "nginx/1.18.0", "X-Powered-By", "PHP/7.4.3", "X-XSS-Protection", "1; mode=block"), true, redirectOK)
	if f := find(t, fs, IDServerInfo); f.Result != Warn || !strings.Contains(f.Value, "nginx/1.18.0") || !strings.Contains(f.Value, "PHP/7.4.3") || f.Graded {
		t.Errorf("server info: %+v", f)
	}
	if f := find(t, fs, IDXSSProtection); f.Result != Info {
		t.Errorf("xss: %+v", f)
	}
	// A name without a version says nothing worth noting, though it may have a digit in it, and X-XSS-Protection: 0 is the advice.
	for _, server := range []string{"cloudflare", "AmazonS3", "ECS (nyb/1D2E)"} {
		fs, _ = Analyze(headers("Server", server, "X-XSS-Protection", "0"), true, redirectOK)
		for _, f := range fs {
			if f.ID == IDServerInfo || f.ID == IDXSSProtection {
				t.Errorf("unexpected %+v", f)
			}
		}
	}
	for _, server := range []string{"Microsoft-IIS/10.0", "PHP/8", "Apache/2.4.1 (Unix)", "Phusion Passenger 6.0.4", "Werkzeug/2 Python/3"} {
		fs, _ = Analyze(headers("Server", server), true, redirectOK)
		if f := find(t, fs, IDServerInfo); f.Result != Warn {
			t.Errorf("%s: %+v", server, f)
		}
	}
}

func TestCookiesKeepNamesAndFlagsNeverValues(t *testing.T) {
	h := headers(
		"Set-Cookie", "session=SECRET-VALUE; Path=/; Secure; HttpOnly; SameSite=Lax",
		"Set-Cookie", "prefs=dark; Path=/",
		"Set-Cookie", "=nameless",
	)
	fs, cookies := Analyze(h, true, redirectOK)
	if len(cookies) != 2 || cookies[0] != (Cookie{Name: "session", Secure: true, HTTPOnly: true, SameSite: "Lax"}) ||
		cookies[1] != (Cookie{Name: "prefs"}) {
		t.Fatalf("%+v", cookies)
	}
	f := find(t, fs, IDCookies)
	if f.Result != Warn || !strings.Contains(f.Detail, "prefs") || strings.Contains(f.Detail, "session") || f.Graded {
		t.Errorf("%+v", f)
	}
	list := listHeaders(h)
	for _, hd := range list {
		if strings.Contains(hd.Value, "SECRET") || strings.Contains(hd.Value, "dark") {
			t.Errorf("a cookie value leaked: %+v", hd)
		}
	}
	if len(list) != 2 || list[0].Value != "session=(value hidden)" {
		t.Errorf("%+v", list)
	}
	// All flags set: a pass.
	_, f2 := analyzeCookies(headers("Set-Cookie", "a=1; Secure; SameSite=Strict"), true)
	if f2.Result != Pass {
		t.Errorf("%+v", f2)
	}
}

func TestLongValuesAreShortened(t *testing.T) {
	long := "default-src 'self' " + strings.Repeat("https://cdn.example.com ", 100)
	f := csp(headers("Content-Security-Policy", long))
	if n := len([]rune(f.Value)); n != maxValue+1 {
		t.Errorf("value is %d characters", n)
	}
	var many []string
	for i := range 100 {
		many = append(many, "X-Custom-"+strings.Repeat("a", i%26+1), "v")
	}
	if got := listHeaders(headers(many...)); len(got) != maxHeaders {
		t.Errorf("%d headers listed", len(got))
	}
}

// --- real requests to local servers, with the production address and port policy ---

type resolver string

func (r resolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return []netip.Addr{netip.MustParseAddr(string(r))}, nil
}

// realService routes port 443 to a TLS server and port 80 to a plain one (nil: port 80 refuses connections).
func realService(t *testing.T, resolvedTo string, tlsH, plainH http.Handler) *Service {
	t.Helper()
	var tlsAddr, plainAddr string
	cfg := safehttp.Config{Resolver: resolver(resolvedTo)}
	if tlsH != nil {
		srv := httptest.NewTLSServer(tlsH)
		t.Cleanup(srv.Close)
		pool := x509.NewCertPool()
		pool.AddCert(srv.Certificate())
		cfg.RootCAs, tlsAddr = pool, srv.Listener.Addr().String()
	}
	if plainH != nil {
		srv := httptest.NewServer(plainH)
		t.Cleanup(srv.Close)
		plainAddr = srv.Listener.Addr().String()
	}
	cfg.Dial = func(ctx context.Context, n, addr string) (net.Conn, error) {
		_, port, _ := net.SplitHostPort(addr)
		to := tlsAddr
		if port == "80" {
			to = plainAddr
		}
		if to == "" {
			return nil, &net.OpError{Op: "dial", Net: n, Err: errors.New("connection refused")}
		}
		return (&net.Dialer{}).DialContext(ctx, n, to)
	}
	return New(cfg)
}

func TestRealRequestReadsHeadersAndTheHTTPRedirect(t *testing.T) {
	var mu sync.Mutex
	var gotUA, gotPath string
	site := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotUA, gotPath = r.Header.Get("User-Agent"), r.URL.Path
		mu.Unlock()
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/home?session=abc", http.StatusFound)
			return
		}
		for i := 0; i < len(strong); i += 2 {
			w.Header().Set(strong[i], strong[i+1])
		}
		w.Header().Add("Set-Cookie", "sid=TOPSECRET; Secure; HttpOnly; SameSite=Lax")
		_, _ = w.Write([]byte("<html>body never read</html>"))
	})
	plain := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.com/", http.StatusMovedPermanently)
	})
	s := realService(t, "93.184.216.34", site, plain)
	r, err := s.Inspect(context.Background(), "https://example.com/private?token=SECRET")
	if err != nil {
		t.Fatal(err)
	}
	if !r.HTTPS || r.StatusCode != 200 || r.Grade != "A+" || r.FinalURL != "https://example.com/home" || r.URL != "https://example.com/" {
		t.Fatalf("%+v", r)
	}
	if f := find(t, r.Findings, IDHTTPSRedirect); f.Result != Pass || !strings.Contains(f.Value, "301") {
		t.Errorf("redirect: %+v", f)
	}
	if len(r.Cookies) != 1 || r.Cookies[0].Name != "sid" {
		t.Errorf("cookies %+v", r.Cookies)
	}
	for _, h := range r.Headers {
		if strings.Contains(h.Value, "TOPSECRET") {
			t.Errorf("cookie value in headers: %+v", h)
		}
	}
	if gotUA != UserAgent || gotPath != "/home" {
		t.Errorf("server saw ua=%q path=%q (the visitor's path must never be sent)", gotUA, gotPath)
	}
}

func TestRealPlainHTTPServingTheSiteFailsTheRedirect(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("X-Content-Type-Options", "nosniff") })
	s := realService(t, "93.184.216.34", ok, ok)
	r, err := s.Inspect(context.Background(), "example.com")
	if err != nil {
		t.Fatal(err)
	}
	if f := find(t, r.Findings, IDHTTPSRedirect); f.Result != Fail || f.Value != "200" {
		t.Errorf("%+v", f)
	}
	// Port 80 closed: nothing insecure to redirect, so it's only noted.
	s = realService(t, "93.184.216.34", ok, nil)
	r, err = s.Inspect(context.Background(), "example.com")
	if err != nil {
		t.Fatal(err)
	}
	if f := find(t, r.Findings, IDHTTPSRedirect); f.Result != Info {
		t.Errorf("port 80 closed: %+v", f)
	}
}

// The http redirect is judged by where it ends, as a visitor's browser would.
func TestRealHTTPRedirectIsFollowedToItsEnd(t *testing.T) {
	ok := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	to := func(url string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, url, http.StatusMovedPermanently) }
	}
	viaWWW := func(end http.Handler) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Host == "example.com" {
				to("http://www.example.com/")(w, r)
				return
			}
			end.ServeHTTP(w, r)
		}
	}
	status := func(code int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }
	}
	for name, c := range map[string]struct {
		plain  http.Handler
		result string
	}{
		"http, then https":              {viaWWW(to("https://www.example.com/")), Pass},
		"http only":                     {viaWWW(ok), Fail},
		"http, then an error":           {viaWWW(status(http.StatusNotFound)), Info},
		"a loop":                        {to("http://example.com/"), Info},
		"no site on port 80":            {status(http.StatusNotFound), Info},
		"a bot blocker on port 80":      {status(http.StatusForbidden), Info},
		"straight to https":             {to("https://example.com/"), Pass},
		"the site, without redirecting": {ok, Fail},
	} {
		t.Run(name, func(t *testing.T) {
			r, err := realService(t, "93.184.216.34", ok, c.plain).Inspect(context.Background(), "example.com")
			if err != nil {
				t.Fatal(err)
			}
			if f := find(t, r.Findings, IDHTTPSRedirect); f.Result != c.result || f.Detail == "" {
				t.Errorf("%+v, want %s", f, c.result)
			}
		})
	}
}

// Someone who asked for http:// must not decide what the next visitor, who asked for the site, is told.
func TestRealAnAnswerForHTTPIsNotReusedForTheSite(t *testing.T) {
	ok := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	s := realService(t, "93.184.216.34", ok, ok)
	for _, in := range []string{"http://example.com", "example.com", "example.com:80", "https://example.com"} {
		r, err := s.Inspect(context.Background(), in)
		if err != nil {
			t.Fatal(err)
		}
		if want := in == "example.com" || in == "https://example.com"; r.HTTPS != want {
			t.Errorf("%s: https %v, want %v", in, r.HTTPS, want)
		}
	}
}

func TestRealSiteWithoutHTTPSIsReadOverHTTPAndGradedF(t *testing.T) {
	plain := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for i := 0; i < len(strong); i += 2 {
			w.Header().Set(strong[i], strong[i+1])
		}
	})
	s := realService(t, "93.184.216.34", nil, plain)
	r, err := s.Inspect(context.Background(), "example.com")
	if err != nil {
		t.Fatal(err)
	}
	if r.HTTPS || r.HTTPSError != ReasonConnect || r.Grade != "F" || r.URL != "http://example.com/" {
		t.Fatalf("%+v", r)
	}
	// Asked for https explicitly, a closed port is the answer.
	if _, err := s.Inspect(context.Background(), "https://example.org"); !isUnreachable(err, ReasonConnect) {
		t.Errorf("explicit https: %v", err)
	}
}

func isUnreachable(err error, reason string) bool {
	var u *UnreachableError
	return errors.As(err, &u) && u.Reason == reason
}

func TestRealRefusals(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "10.0.0.5", "169.254.169.254", "::1"} {
		s := realService(t, ip, http.NotFoundHandler(), http.NotFoundHandler())
		if _, err := s.Inspect(context.Background(), "looks-public.example.com"); !errors.Is(err, ErrBlocked) {
			t.Errorf("%s: %v", ip, err)
		}
	}
	// A redirect to an internal address is refused before it's contacted.
	var calls int
	var mu sync.Mutex
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		http.Redirect(w, r, "https://internal.example.org/admin", http.StatusFound)
	}))
	defer srv.Close()
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	s := New(safehttp.Config{RootCAs: pool, Resolver: switchResolver{"example.com": "93.184.216.34", "internal.example.org": "10.0.0.5"},
		Dial: func(ctx context.Context, n, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
		}})
	if _, err := s.Inspect(context.Background(), "example.com"); !errors.Is(err, ErrBlocked) || calls != 1 {
		t.Errorf("err %v, %d calls", err, calls)
	}
	// A name that doesn't exist.
	if _, err := s.Inspect(context.Background(), "missing.example.net"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
	// Input that isn't a host.
	var invalid *InvalidHostError
	if _, err := s.Inspect(context.Background(), "not a host"); !errors.As(err, &invalid) {
		t.Errorf("invalid: %v", err)
	}
}

type switchResolver map[string]string

func (r switchResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	if ip, ok := r[host]; ok {
		return []netip.Addr{netip.MustParseAddr(ip)}, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}
