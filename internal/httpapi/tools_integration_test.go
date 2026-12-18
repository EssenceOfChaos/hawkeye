package httpapi_test

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"hawkeye/internal/dnslookup"
	"hawkeye/internal/domaincheck"
	"hawkeye/internal/domains"
	"hawkeye/internal/emailcheck"
	"hawkeye/internal/headercheck"
	"hawkeye/internal/safehttp"
	"hawkeye/internal/sitecheck"
	"hawkeye/internal/sslcheck"
)

type staticResolver []string

func (r staticResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	var out []netip.Addr
	for _, s := range r {
		out = append(out, netip.MustParseAddr(s))
	}
	return out, nil
}

// sslService returns a checker whose connections all go to a local TLS server (httptest's certificate is valid for example.com), with the
// production address and port policy: the host name resolves to resolvedTo, which must be public for the connection to be allowed.
func sslService(t *testing.T, resolvedTo string) *sslcheck.Service {
	t.Helper()
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	return sslcheck.New(safehttp.Config{
		RootCAs:  pool,
		Resolver: staticResolver{resolvedTo},
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
		},
	})
}

func TestSSLCheckReturnsTheCertificateReport(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{ssl: sslService(t, "93.184.216.34")})
	c := e.newClient(t)
	r := c.call("POST", "/api/v1/tools/ssl-check", map[string]string{"host": "https://Example.com/pricing"})
	if r.Status != 200 {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
	if r.Body["host"] != "example.com" || r.Body["trusted"] != true || r.Body["hostname_match"] != true {
		t.Fatalf("%v", r.Body)
	}
	cert, ok := r.Body["certificate"].(map[string]any)
	if !ok || cert["not_after"] == nil || cert["sha256_fingerprint"] == nil {
		t.Fatalf("certificate = %v", r.Body["certificate"])
	}
	if _, ok := r.Body["problems"].([]any); !ok {
		t.Fatalf("problems must always be a list: %v", r.Body["problems"])
	}
}

func TestSSLCheckAnswersWhyItCannotCheck(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{ssl: sslService(t, "93.184.216.34")})
	c := e.newClient(t)
	for _, tc := range []struct {
		host, code string
		status     int
	}{
		{"", "INVALID_HOST", 400},
		{"127.0.0.1", "INVALID_HOST", 400},
		{"localhost", "INVALID_HOST", 400},
		{"example.com:8080", "INVALID_HOST", 400},
		{"https://user:pw@example.com", "INVALID_HOST", 400},
	} {
		r := c.call("POST", "/api/v1/tools/ssl-check", map[string]string{"host": tc.host})
		if r.Status != tc.status || errCode(r) != tc.code {
			t.Errorf("%q: %d %v", tc.host, r.Status, r.Body)
		}
	}
}

func TestSSLCheckRefusesHostsThatResolveToPrivateAddresses(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "169.254.169.254", "192.168.0.1"} {
		e := newEnvOpts(t, 1000, envOpts{ssl: sslService(t, ip)})
		r := e.newClient(t).call("POST", "/api/v1/tools/ssl-check", map[string]string{"host": "internal-looking.example.com"})
		if r.Status != 422 || errCode(r) != "HOST_NOT_ALLOWED" {
			t.Errorf("%s: %d %v", ip, r.Status, r.Body)
		}
		if msg, _ := r.Body["error"].(map[string]any)["message"].(string); strings.Contains(msg, ip) {
			t.Errorf("the message must not reveal the address it resolved to: %q", msg)
		}
	}
}

func TestSSLCheckNeedsTheCSRFTokenAndIsOffWithoutAService(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{ssl: sslService(t, "93.184.216.34")})
	c := e.newClient(t)
	c.do("GET", "/api/v1/auth/me", nil, false)
	if r := c.do("POST", "/api/v1/tools/ssl-check", map[string]string{"host": "example.com"}, false); r.Status != 403 {
		t.Errorf("without the CSRF header: %d %v", r.Status, r.Body)
	}
	if r := c.do("GET", "/api/v1/tools/ssl-check?host=example.com", nil, false); r.Status == 200 {
		t.Errorf("a GET must never trigger a check: %d", r.Status)
	}

	off := newEnv(t, 1000)
	if r := off.newClient(t).call("POST", "/api/v1/tools/ssl-check", map[string]string{"host": "example.com"}); r.Status != 503 || errCode(r) != "TOOL_UNAVAILABLE" {
		t.Errorf("%d %v", r.Status, r.Body)
	}
}

func TestSSLCheckIsLimitedPerClient(t *testing.T) {
	e := newEnvOpts(t, 3, envOpts{ssl: sslService(t, "93.184.216.34")})
	c := e.newClient(t)
	var last resp
	for i := 0; i < 4; i++ {
		last = c.call("POST", "/api/v1/tools/ssl-check", map[string]string{"host": "example.com"})
	}
	if last.Status != 429 || errCode(last) != "RATE_LIMITED" {
		t.Errorf("fourth request in a minute: %d %v", last.Status, last.Body)
	}
}

func TestSSLCheckHourlyCapIsSharedAcrossProcesses(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{shared: true, ssl: sslService(t, "93.184.216.34")})
	c := e.newClient(t)
	var status int
	for i := 0; i < 41; i++ {
		status = c.call("POST", "/api/v1/tools/ssl-check", map[string]string{"host": "example.com"}).Status
	}
	if status != 429 {
		t.Errorf("41st request in an hour: %d", status)
	}
}

func TestSSLCheckStoresNothingAboutTheHostsAskedAbout(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{shared: true, ssl: sslService(t, "93.184.216.34")})
	e.newClient(t).call("POST", "/api/v1/tools/ssl-check", map[string]string{"host": "very-specific-host-name.example.com"})
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM rate_limits WHERE key LIKE '%very-specific%'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("rate-limit rows mention the host: %d", n)
	}
}

// siteService returns a website checker whose connections all go to a local TLS server running h (its certificate is valid for example.com).
func siteService(t *testing.T, resolvedTo string, h http.Handler) *sitecheck.Service {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	return sitecheck.New(safehttp.Config{
		RootCAs:  pool,
		Resolver: staticResolver{resolvedTo},
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
		},
	})
}

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("hello")) })
}

func TestSiteCheckReportsWhetherTheSiteAnswers(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{site: siteService(t, "93.184.216.34", okHandler())})
	r := e.newClient(t).call("POST", "/api/v1/tools/site-check", map[string]string{"host": "https://Example.com/some/page?token=x"})
	if r.Status != 200 {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
	if r.Body["host"] != "example.com" || r.Body["url"] != "https://example.com/" || r.Body["verdict"] != "up" || r.Body["reason"] != "ok" ||
		r.Body["status_code"] != float64(200) || r.Body["response_time_ms"] == nil || r.Body["speed"] == nil {
		t.Fatalf("%v", r.Body)
	}

	down := newEnvOpts(t, 1000, envOpts{site: siteService(t, "93.184.216.34", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) }))})
	r = down.newClient(t).call("POST", "/api/v1/tools/site-check", map[string]string{"host": "example.com"})
	if r.Status != 200 || r.Body["verdict"] != "down" || r.Body["reason"] != "http_5xx" || r.Body["status_code"] != float64(503) {
		t.Fatalf("a 503 is an answer about the site, not an API error: %d %v", r.Status, r.Body)
	}
}

func TestSiteCheckRefusesWhatItShouldNotTouch(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{site: siteService(t, "93.184.216.34", okHandler())})
	c := e.newClient(t)
	for _, host := range []string{"", "127.0.0.1", "localhost", "example.com:8080", "https://user:pw@example.com", "ftp://example.com"} {
		if r := c.call("POST", "/api/v1/tools/site-check", map[string]string{"host": host}); r.Status != 400 || errCode(r) != "INVALID_HOST" {
			t.Errorf("%q: %d %v", host, r.Status, r.Body)
		}
	}
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "169.254.169.254", "192.168.0.1"} {
		blocked := newEnvOpts(t, 1000, envOpts{site: siteService(t, ip, okHandler())})
		r := blocked.newClient(t).call("POST", "/api/v1/tools/site-check", map[string]string{"host": "internal-looking.example.com"})
		if r.Status != 422 || errCode(r) != "HOST_NOT_ALLOWED" {
			t.Errorf("%s: %d %v", ip, r.Status, r.Body)
		}
	}
}

func TestSiteCheckNeedsCSRFIsPostOnlyAndOffWithoutAService(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{site: siteService(t, "93.184.216.34", okHandler())})
	c := e.newClient(t)
	c.do("GET", "/api/v1/auth/me", nil, false)
	if r := c.do("POST", "/api/v1/tools/site-check", map[string]string{"host": "example.com"}, false); r.Status != 403 {
		t.Errorf("without the CSRF header: %d %v", r.Status, r.Body)
	}
	if r := c.do("GET", "/api/v1/tools/site-check?host=example.com", nil, false); r.Status == 200 {
		t.Errorf("a GET must never trigger a request to a third party: %d", r.Status)
	}
	off := newEnv(t, 1000)
	if r := off.newClient(t).call("POST", "/api/v1/tools/site-check", map[string]string{"host": "example.com"}); r.Status != 503 || errCode(r) != "TOOL_UNAVAILABLE" {
		t.Errorf("%d %v", r.Status, r.Body)
	}
}

func TestSiteCheckIsLimitedPerClientAndPerHour(t *testing.T) {
	e := newEnvOpts(t, 3, envOpts{site: siteService(t, "93.184.216.34", okHandler())})
	c := e.newClient(t)
	var last resp
	for i := 0; i < 4; i++ {
		last = c.call("POST", "/api/v1/tools/site-check", map[string]string{"host": "example.com"})
	}
	if last.Status != 429 || errCode(last) != "RATE_LIMITED" {
		t.Errorf("fourth request in a minute: %d %v", last.Status, last.Body)
	}

	hourly := newEnvOpts(t, 1000, envOpts{shared: true, site: siteService(t, "93.184.216.34", okHandler())})
	c = hourly.newClient(t)
	var status int
	for i := 0; i < 41; i++ {
		status = c.call("POST", "/api/v1/tools/site-check", map[string]string{"host": "example.com"}).Status
	}
	if status != 429 {
		t.Errorf("41st request in an hour: %d", status)
	}
}

func TestEachToolHasItsOwnPerClientBudget(t *testing.T) {
	e := newEnvOpts(t, 2, envOpts{shared: true, ssl: sslService(t, "93.184.216.34"), site: siteService(t, "93.184.216.34", okHandler())})
	c := e.newClient(t)
	for i := 0; i < 3; i++ {
		c.call("POST", "/api/v1/tools/ssl-check", map[string]string{"host": "example.com"})
	}
	if r := c.call("POST", "/api/v1/tools/ssl-check", map[string]string{"host": "example.com"}); r.Status != 429 {
		t.Fatalf("ssl-check should be limited: %d", r.Status)
	}
	if r := c.call("POST", "/api/v1/tools/site-check", map[string]string{"host": "example.com"}); r.Status != 200 {
		t.Errorf("using one tool must not use up the other's budget: %d %v", r.Status, r.Body)
	}
}

func TestSiteCheckStoresNothingAboutTheHostsAskedAbout(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{shared: true, site: siteService(t, "93.184.216.34", okHandler())})
	e.newClient(t).call("POST", "/api/v1/tools/site-check", map[string]string{"host": "very-specific-host-name.example.com"})
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM rate_limits WHERE key LIKE '%very-specific%'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("rate-limit rows mentioning the host: %d (%v)", n, err)
	}
}

// dnsZone is a fake public resolver for the DNS lookup: every query is answered with rcode, an A query with addr, and a TXT query with txt's value for
// the name asked about (without its trailing dot).
type dnsZone struct {
	rcode dnsmessage.RCode
	addr  [4]byte
	txt   map[string]string
	fail  bool
}

func (z dnsZone) Exchange(_ context.Context, query []byte) ([]byte, error) {
	if z.fail {
		return nil, errors.New("connection refused")
	}
	var m dnsmessage.Message
	if err := m.Unpack(query); err != nil {
		return nil, err
	}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{Response: true, RCode: z.rcode})
	_ = b.StartQuestions()
	_ = b.Question(m.Questions[0])
	_ = b.StartAnswers()
	if q := m.Questions[0]; q.Type == dnsmessage.TypeA && z.rcode == dnsmessage.RCodeSuccess {
		_ = b.AResource(dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET, TTL: 300}, dnsmessage.AResource{A: z.addr})
	} else if v := z.txt[strings.TrimSuffix(q.Name.String(), ".")]; v != "" && q.Type == dnsmessage.TypeTXT {
		_ = b.TXTResource(dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET, TTL: 300}, dnsmessage.TXTResource{TXT: []string{v}})
	}
	return b.Finish()
}

func dnsService(z dnsZone) *dnslookup.Service {
	return dnslookup.New([]dnslookup.Resolver{{Name: "Test resolver", X: z}})
}

func TestDNSLookupReturnsTheRecords(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{dnsTool: dnsService(dnsZone{addr: [4]byte{93, 184, 216, 34}})})
	r := e.newClient(t).call("POST", "/api/v1/tools/dns-lookup", map[string]string{"host": "https://Example.com/path?token=x"})
	if r.Status != 200 {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
	sections, _ := r.Body["sections"].([]any)
	if r.Body["host"] != "example.com" || len(sections) != len(dnslookup.Types) || r.Body["dnssec"] != false {
		t.Fatalf("%v", r.Body)
	}
	a := sections[0].(map[string]any)
	recs := a["records"].([]any)
	if a["type"] != "A" || len(recs) != 1 || recs[0].(map[string]any)["value"] != "93.184.216.34" || recs[0].(map[string]any)["ttl"] != float64(300) {
		t.Errorf("%v", a)
	}
	if rs, _ := r.Body["resolvers"].([]any); len(rs) != 1 || rs[0] != "Test resolver" {
		t.Errorf("resolvers: %v", r.Body["resolvers"])
	}
}

func TestDNSLookupExplainsWhatItCouldNotDo(t *testing.T) {
	missing := newEnvOpts(t, 1000, envOpts{dnsTool: dnsService(dnsZone{rcode: dnsmessage.RCodeNameError})})
	if r := missing.newClient(t).call("POST", "/api/v1/tools/dns-lookup", map[string]string{"host": "nope.example.com"}); r.Status != 422 || errCode(r) != "HOST_NOT_FOUND" {
		t.Errorf("NXDOMAIN: %d %v", r.Status, r.Body)
	}
	down := newEnvOpts(t, 1000, envOpts{dnsTool: dnsService(dnsZone{fail: true})})
	if r := down.newClient(t).call("POST", "/api/v1/tools/dns-lookup", map[string]string{"host": "example.com"}); r.Status != 503 || errCode(r) != "RESOLVERS_UNAVAILABLE" {
		t.Errorf("no resolver answered: %d %v", r.Status, r.Body)
	}
	e := newEnvOpts(t, 1000, envOpts{dnsTool: dnsService(dnsZone{addr: [4]byte{93, 184, 216, 34}})})
	c := e.newClient(t)
	for _, host := range []string{"", "127.0.0.1", "localhost", "printer.local", "intranet"} {
		if r := c.call("POST", "/api/v1/tools/dns-lookup", map[string]string{"host": host}); r.Status != 400 || errCode(r) != "INVALID_HOST" {
			t.Errorf("%q: %d %v", host, r.Status, r.Body)
		}
	}
}

func TestDNSLookupNeedsCSRFIsPostOnlyAndOffWithoutAService(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{dnsTool: dnsService(dnsZone{addr: [4]byte{93, 184, 216, 34}})})
	c := e.newClient(t)
	c.do("GET", "/api/v1/auth/me", nil, false)
	if r := c.do("POST", "/api/v1/tools/dns-lookup", map[string]string{"host": "example.com"}, false); r.Status != 403 {
		t.Errorf("without the CSRF header: %d %v", r.Status, r.Body)
	}
	if r := c.do("GET", "/api/v1/tools/dns-lookup?host=example.com", nil, false); r.Status == 200 {
		t.Errorf("a GET must never trigger a lookup: %d", r.Status)
	}
	off := newEnv(t, 1000)
	if r := off.newClient(t).call("POST", "/api/v1/tools/dns-lookup", map[string]string{"host": "example.com"}); r.Status != 503 || errCode(r) != "TOOL_UNAVAILABLE" {
		t.Errorf("%d %v", r.Status, r.Body)
	}
}

func TestDNSLookupHasItsOwnPerClientBudget(t *testing.T) {
	e := newEnvOpts(t, 2, envOpts{shared: true, site: siteService(t, "93.184.216.34", okHandler()), dnsTool: dnsService(dnsZone{addr: [4]byte{93, 184, 216, 34}})})
	c := e.newClient(t)
	for i := 0; i < 3; i++ {
		c.call("POST", "/api/v1/tools/site-check", map[string]string{"host": "example.com"})
	}
	if r := c.call("POST", "/api/v1/tools/site-check", map[string]string{"host": "example.com"}); r.Status != 429 {
		t.Fatalf("site-check should be limited: %d", r.Status)
	}
	if r := c.call("POST", "/api/v1/tools/dns-lookup", map[string]string{"host": "example.com"}); r.Status != 200 {
		t.Errorf("using one tool must not use up the DNS lookup's budget: %d %v", r.Status, r.Body)
	}
	for i := 0; i < 3; i++ {
		c.call("POST", "/api/v1/tools/dns-lookup", map[string]string{"host": "example.com"})
	}
	if r := c.call("POST", "/api/v1/tools/dns-lookup", map[string]string{"host": "example.com"}); r.Status != 429 {
		t.Errorf("the DNS lookup is limited per client too: %d", r.Status)
	}
}

func emailService(z dnsZone) *emailcheck.Service { return emailcheck.New(dnsService(z)) }

func TestEmailCheckReportsSPFAndDMARC(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{emailTool: emailService(dnsZone{txt: map[string]string{"example.com": "v=spf1 +all", "_dmarc.example.com": "v=DMARC1; p=none"}})})
	r := e.newClient(t).call("POST", "/api/v1/tools/email-check", map[string]string{"host": "https://www.Example.com/page"})
	if r.Status != 200 || r.Body["domain"] != "example.com" || r.Body["host"] != "www.example.com" || r.Body["checked_at"] == nil {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
	fs, _ := r.Body["findings"].([]any)
	if len(fs) != 2 {
		t.Fatalf("%v", r.Body)
	}
	dmarc, spf := fs[0].(map[string]any), fs[1].(map[string]any)
	if dmarc["id"] != "dmarc" || dmarc["code"] != "monitor_only" || dmarc["result"] != "warn" || dmarc["value"] != "v=DMARC1; p=none" {
		t.Errorf("%v", dmarc)
	}
	if spf["id"] != "spf" || spf["code"] != "allow_all" || spf["result"] != "fail" || spf["value"] != "v=spf1 +all" {
		t.Errorf("%v", spf)
	}
}

func TestEmailCheckExplainsWhatItCouldNotDo(t *testing.T) {
	missing := newEnvOpts(t, 1000, envOpts{emailTool: emailService(dnsZone{rcode: dnsmessage.RCodeNameError})})
	if r := missing.newClient(t).call("POST", "/api/v1/tools/email-check", map[string]string{"host": "nope-example.com"}); r.Status != 422 || errCode(r) != "HOST_NOT_FOUND" {
		t.Errorf("NXDOMAIN: %d %v", r.Status, r.Body)
	}
	down := newEnvOpts(t, 1000, envOpts{emailTool: emailService(dnsZone{fail: true})})
	if r := down.newClient(t).call("POST", "/api/v1/tools/email-check", map[string]string{"host": "example.com"}); r.Status != 503 || errCode(r) != "RESOLVERS_UNAVAILABLE" {
		t.Errorf("no resolver answered: %d %v", r.Status, r.Body)
	}
	e := newEnvOpts(t, 1000, envOpts{emailTool: emailService(dnsZone{})})
	c := e.newClient(t)
	for _, host := range []string{"", "127.0.0.1", "localhost", "name.github.io"} {
		if r := c.call("POST", "/api/v1/tools/email-check", map[string]string{"host": host}); r.Status != 400 || errCode(r) != "INVALID_HOST" {
			t.Errorf("%q: %d %v", host, r.Status, r.Body)
		}
	}
}

func TestEmailCheckNeedsCSRFIsPostOnlyAndOffWithoutAService(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{emailTool: emailService(dnsZone{})})
	c := e.newClient(t)
	c.do("GET", "/api/v1/auth/me", nil, false)
	if r := c.do("POST", "/api/v1/tools/email-check", map[string]string{"host": "example.com"}, false); r.Status != 403 {
		t.Errorf("without the CSRF header: %d %v", r.Status, r.Body)
	}
	if r := c.do("GET", "/api/v1/tools/email-check?host=example.com", nil, false); r.Status == 200 {
		t.Errorf("a GET must never trigger a lookup: %d", r.Status)
	}
	off := newEnv(t, 1000)
	if r := off.newClient(t).call("POST", "/api/v1/tools/email-check", map[string]string{"host": "example.com"}); r.Status != 503 || errCode(r) != "TOOL_UNAVAILABLE" {
		t.Errorf("%d %v", r.Status, r.Body)
	}
}

func TestEmailCheckHasItsOwnPerClientBudget(t *testing.T) {
	zone := dnsZone{addr: [4]byte{93, 184, 216, 34}}
	e := newEnvOpts(t, 2, envOpts{shared: true, dnsTool: dnsService(zone), emailTool: emailService(zone)})
	c := e.newClient(t)
	post := func(tool string) int {
		return c.call("POST", "/api/v1/tools/"+tool, map[string]string{"host": "example.com"}).Status
	}
	for range 3 {
		post("dns-lookup")
	}
	if got := post("dns-lookup"); got != 429 {
		t.Fatalf("dns-lookup should be limited: %d", got)
	}
	if got := post("email-check"); got != 200 {
		t.Errorf("using one tool must not use up the email check's budget: %d", got)
	}
	for range 3 {
		post("email-check")
	}
	if got := post("email-check"); got != 429 {
		t.Errorf("the email check is limited per client too: %d", got)
	}
}

// fakeRegistry answers every RDAP registration lookup with reg or err.
type fakeRegistry struct {
	reg domains.Registration
	err error
}

func (f fakeRegistry) Registration(context.Context, string) (domains.Registration, error) {
	return f.reg, f.err
}

func domainService(f fakeRegistry) *domaincheck.Service { return domaincheck.New(f, nil) }

func TestDomainCheckReportsTheRegistration(t *testing.T) {
	expires := time.Now().Add(20 * 24 * time.Hour).UTC()
	e := newEnvOpts(t, 1000, envOpts{domainTool: domainService(fakeRegistry{reg: domains.Registration{Registrar: "Example Registrar", ExpiresAt: &expires,
		Statuses: []string{"client transfer prohibited"}, Nameservers: []string{"ns1.example.net"}}})})
	r := e.newClient(t).call("POST", "/api/v1/tools/domain-check", map[string]string{"host": "https://www.Example.com/page"})
	if r.Status != 200 {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
	if r.Body["domain"] != "example.com" || r.Body["host"] != "www.example.com" || r.Body["status"] != "expiring" || r.Body["source"] != "rdap" ||
		r.Body["registrar"] != "Example Registrar" || r.Body["days_remaining"] == nil || r.Body["expires_at"] == nil {
		t.Fatalf("%v", r.Body)
	}
}

func TestDomainCheckExplainsWhatItCouldNotDo(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{&domains.UnavailableError{Reason: "no record", Final: true}, 422, "DOMAIN_NOT_REGISTERED"},
		{&domains.UnavailableError{Reason: "The registry for .es domains does not publish expiry dates.", NoRDAP: true}, 422, "EXPIRY_UNAVAILABLE"},
		{errors.New("HTTP 429"), 503, "REGISTRY_UNREACHABLE"},
	} {
		e := newEnvOpts(t, 1000, envOpts{domainTool: domainService(fakeRegistry{err: c.err})})
		r := e.newClient(t).call("POST", "/api/v1/tools/domain-check", map[string]string{"host": "example.com"})
		if r.Status != c.status || errCode(r) != c.code {
			t.Errorf("%v: %d %v", c.err, r.Status, r.Body)
		}
		if c.code == "EXPIRY_UNAVAILABLE" && r.Body["error"].(map[string]any)["message"] != "The registry for .es domains does not publish expiry dates." {
			t.Errorf("the registry's reason is passed on: %v", r.Body)
		}
	}
	e := newEnvOpts(t, 1000, envOpts{domainTool: domainService(fakeRegistry{})})
	c := e.newClient(t)
	for _, host := range []string{"", "127.0.0.1", "localhost", "printer.local", "my-site.github.io"} {
		if r := c.call("POST", "/api/v1/tools/domain-check", map[string]string{"host": host}); r.Status != 400 || errCode(r) != "INVALID_HOST" {
			t.Errorf("%q: %d %v", host, r.Status, r.Body)
		}
	}
}

func TestDomainCheckNeedsCSRFIsPostOnlyAndOffWithoutAService(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{domainTool: domainService(fakeRegistry{})})
	c := e.newClient(t)
	c.do("GET", "/api/v1/auth/me", nil, false)
	if r := c.do("POST", "/api/v1/tools/domain-check", map[string]string{"host": "example.com"}, false); r.Status != 403 {
		t.Errorf("without the CSRF header: %d %v", r.Status, r.Body)
	}
	if r := c.do("GET", "/api/v1/tools/domain-check?host=example.com", nil, false); r.Status == 200 {
		t.Errorf("a GET must never trigger a registry lookup: %d", r.Status)
	}
	off := newEnv(t, 1000)
	if r := off.newClient(t).call("POST", "/api/v1/tools/domain-check", map[string]string{"host": "example.com"}); r.Status != 503 || errCode(r) != "TOOL_UNAVAILABLE" {
		t.Errorf("%d %v", r.Status, r.Body)
	}
}

// headerService returns a security headers checker whose connections all go to a local TLS server running h, with the production address and
// port policy (the name resolves to resolvedTo).
func headerService(t *testing.T, resolvedTo string, h http.Handler) *headercheck.Service {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	return headercheck.New(safehttp.Config{
		RootCAs:  pool,
		Resolver: staticResolver{resolvedTo},
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
		},
	})
}

func TestHeaderCheckGradesTheHeaders(t *testing.T) {
	site := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Add("Set-Cookie", "session=SECRET-COOKIE; Secure; HttpOnly; SameSite=Lax")
		_, _ = w.Write([]byte("SECRET-BODY"))
	})
	e := newEnvOpts(t, 1000, envOpts{headerTool: headerService(t, "93.184.216.34", site)})
	r := e.newClient(t).call("POST", "/api/v1/tools/header-check", map[string]string{"host": "https://Example.com/account?token=x"})
	if r.Status != 200 {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
	// HSTS, nosniff and DENY pass; Referrer-Policy and Permissions-Policy are missing (½ each); no CSP: 4 → C.
	if r.Body["host"] != "example.com" || r.Body["url"] != "https://example.com/" || r.Body["https"] != true || r.Body["grade"] != "C" ||
		r.Body["status_code"] != float64(200) {
		t.Fatalf("%v", r.Body)
	}
	findings := r.Body["findings"].([]any)
	if len(findings) < 8 {
		t.Fatalf("%d findings", len(findings))
	}
	if f := findings[0].(map[string]any); f["id"] != "hsts" || f["result"] != "pass" || f["graded"] != true {
		t.Errorf("%v", f)
	}
	if cookies := r.Body["cookies"].([]any); len(cookies) != 1 || cookies[0].(map[string]any)["name"] != "session" {
		t.Errorf("cookies %v", cookies)
	}
	raw, _ := json.Marshal(r.Body)
	if body := string(raw); strings.Contains(body, "SECRET-COOKIE") || strings.Contains(body, "SECRET-BODY") {
		t.Errorf("a cookie value or the page body reached the answer: %s", body)
	}
}

func TestHeaderCheckRefusesWhatItShouldNotTouchAndExplainsFailures(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{headerTool: headerService(t, "93.184.216.34", okHandler())})
	c := e.newClient(t)
	for _, host := range []string{"", "127.0.0.1", "localhost", "example.com:8080", "ftp://example.com"} {
		if r := c.call("POST", "/api/v1/tools/header-check", map[string]string{"host": host}); r.Status != 400 || errCode(r) != "INVALID_HOST" {
			t.Errorf("%q: %d %v", host, r.Status, r.Body)
		}
	}
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "169.254.169.254"} {
		blocked := newEnvOpts(t, 1000, envOpts{headerTool: headerService(t, ip, okHandler())})
		r := blocked.newClient(t).call("POST", "/api/v1/tools/header-check", map[string]string{"host": "internal-looking.example.com"})
		if r.Status != 422 || errCode(r) != "HOST_NOT_ALLOWED" {
			t.Errorf("%s: %d %v", ip, r.Status, r.Body)
		}
	}
	// A certificate that doesn't match the name (httptest's is for example.com) is a TLS failure, explained.
	r := c.call("POST", "/api/v1/tools/header-check", map[string]string{"host": "https://other.example.net"})
	if r.Status != 422 || errCode(r) != "SITE_UNREACHABLE" || !strings.Contains(r.Body["error"].(map[string]any)["message"].(string), "SSL Certificate Checker") {
		t.Errorf("tls: %d %v", r.Status, r.Body)
	}
}

func TestHeaderCheckNeedsCSRFIsPostOnlyAndOffWithoutAService(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{headerTool: headerService(t, "93.184.216.34", okHandler())})
	c := e.newClient(t)
	c.do("GET", "/api/v1/auth/me", nil, false)
	if r := c.do("POST", "/api/v1/tools/header-check", map[string]string{"host": "example.com"}, false); r.Status != 403 {
		t.Errorf("without the CSRF header: %d %v", r.Status, r.Body)
	}
	if r := c.do("GET", "/api/v1/tools/header-check?host=example.com", nil, false); r.Status == 200 {
		t.Errorf("a GET must never trigger a request to a third party: %d", r.Status)
	}
	off := newEnv(t, 1000)
	if r := off.newClient(t).call("POST", "/api/v1/tools/header-check", map[string]string{"host": "example.com"}); r.Status != 503 || errCode(r) != "TOOL_UNAVAILABLE" {
		t.Errorf("%d %v", r.Status, r.Body)
	}
}
