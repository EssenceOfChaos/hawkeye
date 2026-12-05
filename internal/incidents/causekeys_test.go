package incidents

import (
	"slices"
	"strings"
	"testing"

	"hawkeye/internal/checks"
	"hawkeye/internal/notifications"
)

func facts(status int, addr string, headers ...string) *checks.ResponseFacts {
	f := &checks.ResponseFacts{StatusCode: status, ServerAddr: addr}
	for i := 0; i+1 < len(headers); i += 2 {
		f.Headers = append(f.Headers, checks.Header{Name: headers[i], Value: headers[i+1]})
	}
	return f
}

func TestCauseKeys(t *testing.T) {
	cases := []struct {
		name string
		in   CauseInput
		want []string
	}{
		{"own server answering 503", CauseInput{Kind: "http", URL: "https://shop.example.co.uk/health", Category: checks.CatHTTPStatus,
			Facts: facts(503, "203.0.113.7", "Server", "nginx")},
			[]string{"domain:example.co.uk", "ip:203.0.113.7", "net:203.0.113.0/24"}},
		{"own server not answering", CauseInput{Kind: "http", URL: "https://example.com", Category: checks.CatConnect,
			Facts: facts(0, "203.0.113.7")},
			[]string{"domain:example.com", "fail:connect", "ip:203.0.113.7", "net:203.0.113.0/24"}},
		{"behind Cloudflare, which answered 502", CauseInput{Kind: "http", URL: "https://example.com", Category: checks.CatHTTPStatus,
			Facts: facts(502, "104.16.1.1", "Server", "cloudflare", "Cf-Ray", "8a1b-AMS")},
			[]string{"domain:example.com", "provider:cloudflare", "provider:cloudflare:502"}},
		{"behind Cloudflare, which didn't answer: the provider comes from the last good response", CauseInput{Kind: "http", URL: "https://example.com",
			Category: checks.CatTimeout, Facts: facts(0, "104.16.1.1"), LastGood: facts(200, "104.16.1.1", "Cf-Ray", "8a1b-AMS")},
			[]string{"domain:example.com", "fail:timeout", "provider:cloudflare", "provider:cloudflare:no-answer"}},
		{"a DNS failure: the address comes from the last good response", CauseInput{Kind: "http", URL: "https://example.com", Category: checks.CatDNS,
			Facts: facts(0, ""), LastGood: facts(200, "2001:db8:1:2::7", "Server", "Apache")},
			[]string{"domain:example.com", "fail:dns", "ip:2001:db8:1:2::7", "net:2001:db8:1::/48"}},
		{"CloudFront by its edge header", CauseInput{Kind: "http", URL: "https://example.com", Category: checks.CatHTTPStatus,
			Facts: facts(504, "13.32.1.1", "X-Amz-Cf-Pop", "AMS1-C1")},
			[]string{"domain:example.com", "provider:cloudfront", "provider:cloudfront:504"}},
		{"CloudFront by Via", CauseInput{Kind: "http", URL: "https://example.com", Facts: facts(503, "13.32.1.1", "Via", "1.1 abc.cloudfront.net (CloudFront)")},
			[]string{"domain:example.com", "provider:cloudfront", "provider:cloudfront:503"}},
		{"Fastly", CauseInput{Kind: "http", URL: "https://example.com", Facts: facts(503, "151.101.1.1", "X-Served-By", "cache-ams21080-AMS")},
			[]string{"domain:example.com", "provider:fastly", "provider:fastly:503"}},
		{"Vercel", CauseInput{Kind: "http", URL: "https://example.com", Facts: facts(500, "76.76.21.21", "X-Vercel-Id", "fra1::abc")},
			[]string{"domain:example.com", "provider:vercel", "provider:vercel:500"}},
		{"Netlify by its request ID", CauseInput{Kind: "http", URL: "https://example.com", Facts: facts(502, "75.2.60.5", "X-Nf-Request-Id", "01J")},
			[]string{"domain:example.com", "provider:netlify", "provider:netlify:502"}},
		{"Fly.io", CauseInput{Kind: "http", URL: "https://example.com", Facts: facts(502, "66.241.124.1", "Server", "Fly/a1b2c3 (2024-01-01)")},
			[]string{"domain:example.com", "provider:fly", "provider:fly:502"}},
		{"Heroku", CauseInput{Kind: "http", URL: "https://example.com", Facts: facts(503, "54.1.1.1", "Via", "1.1 vegur")},
			[]string{"domain:example.com", "provider:heroku", "provider:heroku:503"}},
		{"GitHub Pages", CauseInput{Kind: "http", URL: "https://example.com", Facts: facts(404, "185.199.108.153", "Server", "GitHub.com")},
			[]string{"domain:example.com", "provider:github-pages", "provider:github-pages:404"}},
		{"Akamai", CauseInput{Kind: "http", URL: "https://example.com", Facts: facts(503, "23.1.1.1", "Server", "AkamaiGHost")},
			[]string{"domain:example.com", "provider:akamai", "provider:akamai:503"}},
		{"Render", CauseInput{Kind: "http", URL: "https://example.com", Facts: facts(502, "216.24.57.1", "Rndr-Id", "abc")},
			[]string{"domain:example.com", "provider:render", "provider:render:502"}},
		{"an assertion failure says nothing shared about how it failed", CauseInput{Kind: "http", URL: "https://example.com", Category: checks.CatAssertion,
			Facts: facts(200, "203.0.113.7")},
			[]string{"domain:example.com", "ip:203.0.113.7", "net:203.0.113.0/24"}},
		{"an address with a port", CauseInput{Kind: "tcp", URL: "db.example.com", Category: checks.CatConnect, Facts: facts(0, "203.0.113.9:5432")},
			[]string{"domain:example.com", "fail:connect", "ip:203.0.113.9", "net:203.0.113.0/24"}},
		{"a monitor addressed by IP has no domain", CauseInput{Kind: "http", URL: "https://203.0.113.7/health", Facts: facts(503, "203.0.113.7")},
			[]string{"ip:203.0.113.7", "net:203.0.113.0/24"}},
		{"a DNS monitor: its domain and how it failed", CauseInput{Kind: "dns", URL: "mail.example.org", Category: checks.CatDNS},
			[]string{"domain:example.org", "fail:dns"}},
		{"a heartbeat shares nothing with a server", CauseInput{Kind: "heartbeat", URL: "", Category: "missed_ping"}, nil},
		{"nothing known", CauseInput{Kind: "http", URL: "not a url"}, nil},
	}
	for _, c := range cases {
		if got := CauseKeys(c.in); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n got %v\nwant %v", c.name, got, c.want)
		}
	}
}

func TestCauseKeysFitTheColumn(t *testing.T) {
	long := "https://" + strings.Repeat("sub.", 100) + "example.com"
	for _, k := range CauseKeys(CauseInput{Kind: "http", URL: long, Facts: facts(503, "203.0.113.7", "Server", "cloudflare")}) {
		if len(k) < 3 || len(k) > 300 {
			t.Fatalf("key %q does not fit the column", k)
		}
	}
}

// Alerts name each provider for people (notifications.ProviderName): every provider a cause key can name needs one.
func TestEveryProviderHasAName(t *testing.T) {
	for _, p := range providers {
		if notifications.ProviderName(p.key) == p.key {
			t.Errorf("provider %q has no name in notifications.providerNames", p.key)
		}
	}
}
