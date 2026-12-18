// Package headercheck is the free security headers checker: it requests the home page of a public site once and grades the security headers
// in the answer (HSTS, Content-Security-Policy, X-Content-Type-Options, clickjacking protection, Referrer-Policy and Permissions-Policy), and
// notes a few others: whether plain http redirects to https, Cross-Origin-Opener-Policy, version numbers in Server and X-Powered-By, the
// deprecated X-XSS-Protection, and the flags on cookies the page sets.
//
// It uses the SSRF-safe client (internal/safehttp: public addresses only, ports 80 and 443, every redirect hop revalidated) and the shared
// limits of internal/toolguard. As with the website status checker, only the host is used: the request is always GET /, so a pasted link with a
// token in it is never sent anywhere. The body is never read. Cookie values are never kept or returned, only their names and flags.
package headercheck

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"hawkeye/internal/checks"
	"hawkeye/internal/publichost"
	"hawkeye/internal/safehttp"
	"hawkeye/internal/toolguard"
)

// UserAgent identifies the checker to the sites it visits.
const UserAgent = "HawkEye-SecurityHeaders/1.0 (+https://hawkeye.observer/tools/security-headers-checker)"

var (
	// ErrBlocked means the name resolves to an address that may not be contacted. The visitor is not told which.
	ErrBlocked = errors.New("destination not permitted")
	// ErrNotFound means the name does not exist in DNS.
	ErrNotFound = errors.New("host not found")
	// ErrBusy comes from the shared limits.
	ErrBusy = toolguard.ErrBusy
)

type TargetLimitedError = toolguard.TargetLimitedError
type InvalidHostError = publichost.InvalidHostError

// UnreachableError means the site gave no answer whose headers could be read. Reason is one of the Reason values.
type UnreachableError struct{ Reason string }

func (e *UnreachableError) Error() string { return "site unreachable: " + e.Reason }

// Reasons a site could not be read.
const (
	ReasonConnect  = "connect"
	ReasonTLS      = "tls"
	ReasonTimeout  = "timeout"
	ReasonRedirect = "redirect"
	ReasonOther    = "other"
)

// Results of a finding.
const (
	Pass = "pass" // set, and set well
	Warn = "warn" // set with a weakness, or missing where the risk is small
	Fail = "fail" // missing, or set in a way that does nothing
	Info = "info" // not graded
)

// Finding IDs. The first six are graded.
const (
	IDHSTS               = "hsts"
	IDCSP                = "csp"
	IDContentTypeOptions = "content_type_options"
	IDFrame              = "frame"
	IDReferrerPolicy     = "referrer_policy"
	IDPermissionsPolicy  = "permissions_policy"
	IDHTTPSRedirect      = "https_redirect"
	IDCOOP               = "coop"
	IDServerInfo         = "server_info"
	IDXSSProtection      = "xss_protection"
	IDCookies            = "cookies"
)

var graded = []string{IDHSTS, IDCSP, IDContentTypeOptions, IDFrame, IDReferrerPolicy, IDPermissionsPolicy}

// Finding is the verdict on one header, or a group of them.
type Finding struct {
	ID     string `json:"id"`
	Header string `json:"header"`          // the header (or headers) it is about
	Result string `json:"result"`          // Pass, Warn, Fail or Info
	Value  string `json:"value,omitempty"` // what the site sent, shortened
	Detail string `json:"detail"`          // what that means, in a sentence or two
	Graded bool   `json:"graded"`
}

// Header is one response header as received (Set-Cookie with its value hidden).
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Cookie is the flags on one cookie the page sets. Its value is never kept.
type Cookie struct {
	Name     string `json:"name"`
	Secure   bool   `json:"secure"`
	HTTPOnly bool   `json:"http_only"`
	SameSite string `json:"same_site,omitempty"`
}

// Report is the answer for one host.
type Report struct {
	Host       string    `json:"host"`
	URL        string    `json:"url"`                 // what was requested
	FinalURL   string    `json:"final_url,omitempty"` // where redirects ended, when somewhere else (without its query)
	StatusCode int       `json:"status_code"`
	HTTPS      bool      `json:"https"`                 // the headers came over https
	HTTPSError string    `json:"https_error,omitempty"` // why https failed, when the answer came over plain http instead
	CheckedAt  time.Time `json:"checked_at"`
	Grade      string    `json:"grade"` // A+, A, B, C, D or F
	Findings   []Finding `json:"findings"`
	Cookies    []Cookie  `json:"cookies,omitempty"`
	Headers    []Header  `json:"headers"`
}

const (
	attemptTimeout = 7 * time.Second
	totalTimeout   = 18 * time.Second // https, perhaps http, and the http redirect probe
	cacheTTL       = 30 * time.Second // short: a visitor who just added a header will check again

	maxValue   = 400
	maxHeaders = 60
	maxCookies = 20
	maxName    = 64
)

type Service struct {
	client *http.Client
	now    func() time.Time
	guard  *toolguard.Guard[Report]
}

// New builds a Service whose requests follow cfg's destination policy (the zero Config is the strict production policy).
func New(cfg safehttp.Config) *Service {
	return &Service{client: safehttp.New(cfg, attemptTimeout), now: time.Now,
		guard: toolguard.New[Report](toolguard.Options{Timeout: totalTimeout, CacheTTL: cacheTTL})}
}

// Inspect checks the host a visitor typed. A bare domain is tried over https, then over plain http if https could not connect or negotiate
// TLS (the report then says so, and grades it F). Errors are ErrBlocked, ErrNotFound, *UnreachableError, ErrBusy, *TargetLimitedError,
// *InvalidHostError, or the context's error.
func (s *Service) Inspect(ctx context.Context, input string) (Report, error) {
	t, err := publichost.Parse(input)
	if err != nil {
		return Report{}, err
	}
	key := t.Host
	if t.Scheme == "http" || (t.Scheme == "" && t.Port == "80") {
		key = "http://" + t.Host // asked for plain http: not the answer for someone who asked for the site
	}
	return s.guard.Do(ctx, key, func(ctx context.Context) (Report, error) { return s.run(ctx, t) })
}

func (s *Service) run(ctx context.Context, t publichost.Target) (Report, error) {
	scheme := t.Scheme
	if scheme == "" && t.Port == "80" {
		scheme = "http"
	}
	if scheme == "" {
		scheme = "https"
	}
	res, err := s.get(ctx, scheme+"://"+t.Host+"/", true)
	httpsError := ""
	var unreachable *UnreachableError
	if scheme == "https" && t.Scheme == "" && errors.As(err, &unreachable) && (unreachable.Reason == ReasonConnect || unreachable.Reason == ReasonTLS) {
		// https could not connect or negotiate TLS: read plain http instead, which still tells the visitor what the site sends.
		plain, perr := s.get(ctx, "http://"+t.Host+"/", true)
		if perr == nil {
			res, err, httpsError, scheme = plain, nil, unreachable.Reason, "http"
		}
	}
	if err != nil {
		return Report{}, err
	}
	r := Report{Host: t.Host, URL: scheme + "://" + t.Host + "/", StatusCode: res.StatusCode, HTTPSError: httpsError, CheckedAt: s.now().UTC()}
	if final := res.Request.URL; final != nil {
		r.HTTPS = final.Scheme == "https"
		if u := withoutQuery(final); u != r.URL {
			r.FinalURL = shorten(u)
		}
	}
	redirect := Finding{ID: IDHTTPSRedirect, Header: "http:// → https://"}
	if r.HTTPS {
		redirect = s.httpRedirect(ctx, t.Host)
	} else {
		redirect.Result, redirect.Detail = Fail, "The site isn’t served over HTTPS, so there is nothing to redirect to."
	}
	r.Findings, r.Cookies = Analyze(res.Header, r.HTTPS, redirect)
	r.Grade = Grade(r.Findings, r.HTTPS)
	r.Headers = listHeaders(res.Header)
	return r, nil
}

// get requests url (following redirects when follow is set) and returns the response with its body closed unread.
func (s *Service) get(ctx context.Context, url string, follow bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "text/html,*/*;q=0.8")
	c := s.client
	if !follow {
		cp := *s.client
		cp.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		c = &cp
	}
	res, err := c.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err() // the visitor went away, or the deadline passed
		}
		return nil, classify(err)
	}
	_ = res.Body.Close()
	return res, nil
}

func classify(err error) error {
	switch cat, _ := checks.Classify(err); cat {
	case checks.CatBlocked:
		return ErrBlocked
	case checks.CatDNS:
		return ErrNotFound
	case checks.CatConnect:
		return &UnreachableError{Reason: ReasonConnect}
	case checks.CatTLS:
		return &UnreachableError{Reason: ReasonTLS}
	case checks.CatTimeout:
		return &UnreachableError{Reason: ReasonTimeout}
	case checks.CatRedirect:
		return &UnreachableError{Reason: ReasonRedirect}
	}
	return &UnreachableError{Reason: ReasonOther}
}

// httpRedirect asks for http://host/ to see whether plain http sends visitors to https, at once or after other http addresses
// (http://example.com, http://www.example.com, https://www.example.com is common).
func (s *Service) httpRedirect(ctx context.Context, host string) Finding {
	f := Finding{ID: IDHTTPSRedirect, Header: "http:// → https://"}
	res, err := s.get(ctx, "http://"+host+"/", false)
	switch {
	case err != nil:
		f.Result, f.Detail = Info, "Plain http (port 80) didn’t answer, so visitors who type http:// can’t reach the site insecurely, or at all."
	case res.StatusCode >= 300 && res.StatusCode < 400 && strings.HasPrefix(strings.ToLower(res.Header.Get("Location")), "https://"):
		f.Result, f.Value = Pass, strconv.Itoa(res.StatusCode)+" → "+shorten(res.Header.Get("Location"))
		f.Detail = "Plain http redirects to https."
	case res.StatusCode >= 300 && res.StatusCode < 400:
		f.Value = strconv.Itoa(res.StatusCode) + " → " + shorten(res.Header.Get("Location"))
		end, err := s.get(ctx, "http://"+host+"/", true)
		switch {
		case err != nil:
			f.Result, f.Detail = Info, "Plain http redirects, but we couldn’t follow it to the end, so we can’t tell whether it leads to https."
		case end.Request.URL.Scheme == "https":
			f.Result, f.Detail = Pass, "Plain http redirects to https, after another http address. Redirecting straight to https is better."
		case end.StatusCode >= 400:
			f.Result, f.Detail = Info, fmt.Sprintf("Plain http redirects to an http address that answers with status %d, so it doesn’t serve the site.", end.StatusCode)
		default:
			f.Result, f.Detail = Fail, "Plain http redirects, but not to an https address."
		}
	case res.StatusCode >= 400: // nothing there, or a bot blocker
		f.Result, f.Value = Info, strconv.Itoa(res.StatusCode)
		f.Detail = fmt.Sprintf("Plain http answered our check with status %d, not the site, so we can’t tell where it sends visitors.", res.StatusCode)
	default:
		f.Result, f.Value = Fail, strconv.Itoa(res.StatusCode)
		f.Detail = "Plain http serves the site instead of redirecting to https, so a visitor who types the address without https:// isn’t protected."
	}
	return f
}

// Analyze grades the headers of one response. redirect is the finding about plain http, made separately.
func Analyze(h http.Header, https bool, redirect Finding) ([]Finding, []Cookie) {
	cookies, cookieFinding := analyzeCookies(h, https)
	out := []Finding{
		hsts(h, https),
		csp(h),
		contentTypeOptions(h),
		frame(h),
		referrerPolicy(h),
		permissionsPolicy(h),
		redirect,
		coop(h),
	}
	if f, ok := serverInfo(h); ok {
		out = append(out, f)
	}
	if f, ok := xssProtection(h); ok {
		out = append(out, f)
	}
	if cookieFinding != nil {
		out = append(out, *cookieFinding)
	}
	for i := range out {
		out[i].Graded = slices.Contains(graded, out[i].ID)
	}
	return out, cookies
}

// Grade turns the graded findings into a letter: a pass counts 1 and a warning ½ of the six. A+ needs all six passing and plain http
// redirecting to https. A site not served over HTTPS gets F, whatever else it sends.
func Grade(findings []Finding, https bool) string {
	var score float64
	all, redirectFails := true, false
	for _, f := range findings {
		if f.ID == IDHTTPSRedirect && f.Result == Fail {
			redirectFails = true
		}
		if !f.Graded {
			continue
		}
		switch f.Result {
		case Pass:
			score++
		case Warn:
			score += 0.5
			all = false
		default:
			all = false
		}
	}
	switch {
	case !https:
		return "F"
	case all && !redirectFails:
		return "A+"
	case score >= 5.5:
		return "A"
	case score >= 4.5:
		return "B"
	case score >= 3.5:
		return "C"
	case score >= 2.5:
		return "D"
	}
	return "F"
}

func get(h http.Header, name string) (string, bool) {
	vs := h.Values(name)
	if len(vs) == 0 {
		return "", false
	}
	return strings.TrimSpace(strings.Join(vs, ", ")), true
}

func hsts(h http.Header, https bool) Finding {
	f := Finding{ID: IDHSTS, Header: "Strict-Transport-Security"}
	if !https {
		f.Result, f.Detail = Fail, "The site isn’t served over HTTPS, so browsers can’t be told to always use it. Set up HTTPS first."
		return f
	}
	v, ok := get(h, f.Header)
	if !ok {
		f.Result, f.Detail = Fail, "Missing. Without it, a visitor’s first request can go over plain http and be intercepted or redirected."
		return f
	}
	f.Value = shorten(v)
	maxAge := -1
	for _, part := range strings.Split(v, ";") {
		k, val, _ := strings.Cut(strings.TrimSpace(part), "=")
		if strings.EqualFold(strings.TrimSpace(k), "max-age") {
			if n, err := strconv.Atoi(strings.Trim(strings.TrimSpace(val), `"`)); err == nil {
				maxAge = n
			}
			break
		}
	}
	const year = 365 * 24 * 60 * 60
	switch {
	case maxAge < 0:
		f.Result, f.Detail = Fail, "Set, but without a valid max-age, so browsers ignore it."
	case maxAge == 0:
		f.Result, f.Detail = Fail, "max-age=0 tells browsers to forget the site’s HTTPS requirement."
	case maxAge < year:
		f.Result, f.Detail = Warn, fmt.Sprintf("Set, but max-age is %s. A year (31536000) or more is recommended.", ageText(maxAge))
	default:
		f.Result, f.Detail = Pass, "Browsers will only use HTTPS for this site for "+ageText(maxAge)+"."
		if !strings.Contains(strings.ToLower(v), "includesubdomains") {
			f.Detail += " Add includeSubDomains once every subdomain serves HTTPS."
		}
	}
	return f
}

func ageText(secs int) string {
	switch {
	case secs >= 365*24*3600:
		return plural(secs/(365*24*3600), "year")
	case secs >= 24*3600:
		return plural(secs/(24*3600), "day")
	case secs >= 3600:
		return plural(secs/3600, "hour")
	}
	return plural(secs, "second")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

// directives parses a Content-Security-Policy into lower-cased directive names and their sources (several policies are merged: a source
// list from the first policy that has the directive is used, which is enough to judge it).
func directives(policy string) map[string][]string {
	out := map[string][]string{}
	for _, d := range strings.FieldsFunc(policy, func(r rune) bool { return r == ';' || r == ',' }) {
		fields := strings.Fields(d)
		if len(fields) == 0 {
			continue
		}
		name := strings.ToLower(fields[0])
		if _, seen := out[name]; !seen {
			out[name] = fields[1:]
		}
	}
	return out
}

func csp(h http.Header) Finding {
	f := Finding{ID: IDCSP, Header: "Content-Security-Policy"}
	v, ok := get(h, f.Header)
	if !ok {
		if ro, ok := get(h, "Content-Security-Policy-Report-Only"); ok {
			f.Header, f.Value = "Content-Security-Policy-Report-Only", shorten(ro)
			f.Result, f.Detail = Warn, "Only a report-only policy is set: browsers report what it would block but block nothing. Enforce it once the reports are clean."
			return f
		}
		f.Result, f.Detail = Fail, "Missing. A policy limits where scripts and other content can load from, the main defense against cross-site scripting."
		return f
	}
	f.Value = shorten(v)
	d := directives(v)
	scripts, ok := d["script-src"]
	if !ok {
		scripts, ok = d["default-src"]
	}
	if !ok {
		f.Result, f.Detail = Warn, "Set, but without script-src or default-src, so it doesn’t limit where scripts load from."
		return f
	}
	var issues []string
	lower := make([]string, len(scripts))
	for i, s := range scripts {
		lower[i] = strings.ToLower(s)
	}
	nonceOrHash := slices.ContainsFunc(lower, func(s string) bool {
		return strings.HasPrefix(s, "'nonce-") || strings.HasPrefix(s, "'sha256-") || strings.HasPrefix(s, "'sha384-") || strings.HasPrefix(s, "'sha512-")
	})
	if slices.Contains(lower, "'unsafe-inline'") && !nonceOrHash && !slices.Contains(lower, "'strict-dynamic'") {
		issues = append(issues, "'unsafe-inline' lets any inline script run")
	}
	if slices.Contains(lower, "'unsafe-eval'") {
		issues = append(issues, "'unsafe-eval' lets scripts run text as code")
	}
	// With 'strict-dynamic' and a nonce or hash, browsers ignore host and scheme sources (they are only a fallback for old browsers).
	strictDynamic := nonceOrHash && slices.Contains(lower, "'strict-dynamic'")
	if !strictDynamic && slices.ContainsFunc(lower, func(s string) bool { return s == "*" || s == "http:" || s == "https:" || s == "data:" }) {
		issues = append(issues, "a wildcard or scheme-only source lets scripts load from almost anywhere")
	}
	if len(issues) > 0 {
		f.Result, f.Detail = Warn, "Set, but "+strings.Join(issues, "; ")+"."
		return f
	}
	f.Result, f.Detail = Pass, "Scripts can only load from the sources the policy lists."
	return f
}

func contentTypeOptions(h http.Header) Finding {
	f := Finding{ID: IDContentTypeOptions, Header: "X-Content-Type-Options"}
	v, ok := get(h, f.Header)
	switch {
	case !ok:
		f.Result, f.Detail = Fail, "Missing. Set it to nosniff so browsers don’t guess a file’s type and run, say, an uploaded text file as a script."
	case strings.EqualFold(v, "nosniff"):
		f.Value, f.Result, f.Detail = v, Pass, "Browsers won’t guess file types."
	default:
		f.Value, f.Result, f.Detail = shorten(v), Fail, "Set to something other than nosniff, which is the only value browsers act on."
	}
	return f
}

func frame(h http.Header) Finding {
	f := Finding{ID: IDFrame, Header: "X-Frame-Options"}
	if v, ok := get(h, "Content-Security-Policy"); ok {
		if fa, ok := directives(v)["frame-ancestors"]; ok {
			f.Header, f.Value = "Content-Security-Policy: frame-ancestors", shorten(strings.Join(fa, " "))
			if slices.Contains(fa, "*") {
				f.Result, f.Detail = Fail, "frame-ancestors * lets any site embed this one."
				return f
			}
			f.Result, f.Detail = Pass, "Only the sites the policy lists can embed this one in a frame, which prevents clickjacking."
			return f
		}
	}
	v, ok := get(h, f.Header)
	switch {
	case !ok:
		f.Result, f.Detail = Fail, "Missing, and the policy has no frame-ancestors. Any site can embed this one in a frame and trick visitors into clicking (clickjacking)."
	case strings.EqualFold(v, "deny") || strings.EqualFold(v, "sameorigin"):
		f.Value, f.Result, f.Detail = v, Pass, "Other sites can’t embed this one in a frame, which prevents clickjacking."
	case strings.HasPrefix(strings.ToLower(v), "allow-from"):
		f.Value, f.Result, f.Detail = shorten(v), Warn, "ALLOW-FROM is ignored by current browsers. Use the policy’s frame-ancestors instead."
	default:
		f.Value, f.Result, f.Detail = shorten(v), Fail, "Not a value browsers recognize (DENY or SAMEORIGIN)."
	}
	return f
}

func referrerPolicy(h http.Header) Finding {
	f := Finding{ID: IDReferrerPolicy, Header: "Referrer-Policy"}
	v, ok := get(h, f.Header)
	if !ok {
		f.Result, f.Detail = Warn, "Missing. Current browsers then default to strict-origin-when-cross-origin, which is reasonable, but setting it makes sure."
		return f
	}
	f.Value = shorten(v)
	// Browsers use the last value they recognize.
	last := ""
	for _, p := range strings.Split(v, ",") {
		switch p = strings.ToLower(strings.TrimSpace(p)); p {
		case "no-referrer", "no-referrer-when-downgrade", "same-origin", "origin", "strict-origin", "origin-when-cross-origin",
			"strict-origin-when-cross-origin", "unsafe-url":
			last = p
		}
	}
	switch last {
	case "":
		f.Result, f.Detail = Fail, "Not a value browsers recognize."
	case "unsafe-url", "no-referrer-when-downgrade":
		f.Result, f.Detail = Warn, last+" sends the full address of the page, path and query included, to other sites."
	default:
		f.Result, f.Detail = Pass, "Other sites don’t see the full address of the page a visitor came from."
	}
	return f
}

func permissionsPolicy(h http.Header) Finding {
	f := Finding{ID: IDPermissionsPolicy, Header: "Permissions-Policy"}
	if v, ok := get(h, f.Header); ok {
		f.Value, f.Result, f.Detail = shorten(v), Pass, "The site says which browser features (camera, microphone, location and so on) it and embedded content may use."
		return f
	}
	f.Result, f.Detail = Warn, "Missing. It turns off browser features (camera, microphone, location) the site doesn’t use, so injected or embedded content can’t ask for them."
	return f
}

func coop(h http.Header) Finding {
	f := Finding{ID: IDCOOP, Header: "Cross-Origin-Opener-Policy"}
	if v, ok := get(h, f.Header); ok {
		f.Value, f.Result, f.Detail = shorten(v), Info, "Set: pages this one opens, or that open it, are kept apart from it."
		return f
	}
	f.Result, f.Detail = Info, "Not set. same-origin keeps other sites’ windows from reaching into this one; check sign-in pop-ups still work."
	return f
}

// versionRE finds a version number (nginx/1.18.0, PHP/8, 4.0.30319), and not any digit: "AmazonS3" announces none.
var versionRE = regexp.MustCompile(`\d+\.\d|/\d+(?:$|[\s;,)])`)

// serverInfo reports software versions the site announces; absent, or without a version, there is nothing to say.
func serverInfo(h http.Header) (Finding, bool) {
	var shown []string
	for _, name := range []string{"Server", "X-Powered-By", "X-AspNet-Version", "X-AspNetMvc-Version"} {
		if v, ok := get(h, name); ok && versionRE.MatchString(v) {
			shown = append(shown, name+": "+v)
		}
	}
	if len(shown) == 0 {
		return Finding{}, false
	}
	return Finding{ID: IDServerInfo, Header: "Server, X-Powered-By", Result: Warn, Value: shorten(strings.Join(shown, "; ")),
		Detail: "These announce software versions, which tells an attacker which known weaknesses to try. Hide the version numbers."}, true
}

func xssProtection(h http.Header) (Finding, bool) {
	v, ok := get(h, "X-XSS-Protection")
	if !ok || strings.TrimSpace(v) == "0" {
		return Finding{}, false
	}
	return Finding{ID: IDXSSProtection, Header: "X-XSS-Protection", Result: Info, Value: shorten(v),
		Detail: "Current browsers ignore it, and the old filter it turned on could be abused. Remove it or set it to 0, and rely on Content-Security-Policy."}, true
}

func analyzeCookies(h http.Header, https bool) ([]Cookie, *Finding) {
	var out []Cookie
	for _, raw := range h.Values("Set-Cookie") {
		c, ok := parseCookie(raw)
		if !ok {
			continue
		}
		if len(out) == maxCookies {
			break
		}
		out = append(out, c)
	}
	if len(out) == 0 {
		return nil, nil
	}
	var insecure, noSameSite []string
	for _, c := range out {
		if https && !c.Secure {
			insecure = append(insecure, c.Name)
		}
		if c.SameSite == "" {
			noSameSite = append(noSameSite, c.Name)
		}
	}
	f := &Finding{ID: IDCookies, Header: "Set-Cookie", Value: plural(len(out), "cookie")}
	switch {
	case len(insecure) > 0:
		f.Result, f.Detail = Warn, "Without Secure, a browser also sends these over plain http: "+strings.Join(insecure, ", ")+"."
	case len(noSameSite) > 0:
		f.Result, f.Detail = Info, "These don’t set SameSite (browsers then treat them as Lax): "+strings.Join(noSameSite, ", ")+"."
	default:
		f.Result, f.Detail = Pass, "Every cookie is Secure and sets SameSite. Session cookies should also be HttpOnly, so scripts can’t read them."
	}
	return out, f
}

// parseCookie reads a Set-Cookie header's name and flags, never its value.
func parseCookie(raw string) (Cookie, bool) {
	parts := strings.Split(raw, ";")
	name, _, ok := strings.Cut(parts[0], "=")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return Cookie{}, false
	}
	if r := []rune(name); len(r) > maxName {
		name = string(r[:maxName]) + "…"
	}
	c := Cookie{Name: name}
	for _, p := range parts[1:] {
		k, v, _ := strings.Cut(strings.TrimSpace(p), "=")
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "secure":
			c.Secure = true
		case "httponly":
			c.HTTPOnly = true
		case "samesite":
			switch strings.ToLower(strings.TrimSpace(v)) {
			case "strict":
				c.SameSite = "Strict"
			case "lax":
				c.SameSite = "Lax"
			case "none":
				c.SameSite = "None"
			}
		}
	}
	return c, true
}

// listHeaders is the response headers as received, sorted by name, with every Set-Cookie value hidden.
func listHeaders(h http.Header) []Header {
	names := make([]string, 0, len(h))
	for name := range h {
		names = append(names, name)
	}
	slices.Sort(names)
	var out []Header
	for _, name := range names {
		for _, v := range h[name] {
			if len(out) == maxHeaders {
				return out
			}
			if name == "Set-Cookie" {
				c, ok := parseCookie(v)
				if !ok {
					continue
				}
				v = c.Name + "=(value hidden)"
			}
			out = append(out, Header{Name: name, Value: shorten(v)})
		}
	}
	return out
}

func withoutQuery(u *url.URL) string {
	c := *u
	c.RawQuery, c.Fragment, c.User = "", "", nil
	return c.String()
}

func shorten(s string) string {
	if r := []rune(s); len(r) > maxValue {
		return string(r[:maxValue]) + "…"
	}
	return s
}
