package checkly

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"hawkeye/internal/checks"
	"hawkeye/internal/imports"
	"hawkeye/internal/monitors"
)

// website maps API and URL checks.
func (m *mapper) website(c Check) {
	req := c.Request
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}
	address := requestURL(req.URL, req.QueryParameters)
	if !slices.Contains(monitors.Methods, method) {
		m.cantMove(c, "", "HawkEye doesn't send this request method.")
		return
	}
	if _, why := monitors.NormalizeURL(address); why != "" {
		m.cantReach(c, "Its address "+why+".")
		return
	}
	body, graphql, ctype := requestBody(req, method)
	if body != nil && (len(*body) > monitors.MaxBodyBytes || !utf8.ValidString(*body)) {
		m.cantMove(c, "", fmt.Sprintf("Its body isn't text of at most %d KB, the most HawkEye sends.", monitors.MaxBodyBytes>>10))
		return
	}

	var ask []func()
	writes := checks.WriteMethod(method)
	if graphql != nil {
		writes = monitors.RequestWrites(&method, graphql)
	}
	it := m.base(c, writes, &ask)
	in := &it.Monitor.Input
	in.URL, in.Method, in.Body, in.GraphQL = address, &method, body, graphql
	m.credentials(&it, req)
	m.headers(&it, req.Headers)
	if ctype != "" && !hasHeader(in.Headers, "Content-Type") && len(in.Headers) < monitors.MaxHeaders {
		in.Headers = append(in.Headers, checks.Header{Name: "Content-Type", Value: ctype})
	}
	if req.Body != "" && body == nil && graphql == nil && req.BodyType != "NONE" {
		it.Changes = append(it.Changes, imports.Change{Text: fmt.Sprintf("Its body is left out: HawkEye sends none with %s.", method)})
	}
	limits(c, &it)

	noRedirects := req.FollowRedirects != nil && !*req.FollowRedirects
	if noRedirects {
		it.Changes = append(it.Changes, imports.Change{Reason: imports.ReasonRedirectsOff, Text: "HawkEye always follows redirects."})
	}
	if req.SkipSSL {
		m.sslNoted = append(m.sslNoted, it.Ref)
	}
	it.Changes = append(it.Changes, ipv6(c)...)

	codes, statusKept := statusCodes(req.Assertions, c.ShouldFail, noRedirects)
	in.ExpectedStatusCodes = codes
	kept := 0
	for i, a := range req.Assertions {
		if a.Source == "STATUS_CODE" {
			if statusKept[i] {
				kept++
			} else {
				it.Changes = append(it.Changes, drop(a))
			}
			continue
		}
		as, ok := bodyAssertion(a)
		switch {
		case !ok || method == http.MethodHead: // HEAD responses have no body
			it.Changes = append(it.Changes, drop(a))
		case len(in.Assertions) == monitors.MaxAssertions:
			it.Changes = append(it.Changes, dropped(fmt.Sprintf("A %s assertion doesn't move: HawkEye takes up to %d.", kind(a), monitors.MaxAssertions)))
		default:
			in.Assertions = append(in.Assertions, as)
			kept++
		}
	}
	m.allDropped(it.Ref, len(req.Assertions), kept, &ask)
	m.finish(it, ask)
}

// requestURL is the address with the query parameters Checkly keeps apart added to its own.
func requestURL(raw string, params []KeyValue) string {
	raw = strings.TrimSpace(raw)
	base, fragment, hasFragment := strings.Cut(raw, "#")
	for _, p := range params {
		if p.Key == "" {
			continue
		}
		sep := "?"
		if strings.Contains(base, "?") {
			sep = "&"
		}
		base += sep + url.QueryEscape(p.Key) + "=" + url.QueryEscape(p.Value)
	}
	if hasFragment {
		base += "#" + fragment
	}
	return base
}

// requestBody is the body to send, as text or as a GraphQL request, and the content type Checkly gives it.
func requestBody(req *Request, method string) (body *string, graphql *monitors.GraphQLInput, contentType string) {
	if req.Body == "" || req.BodyType == "NONE" || !checks.WriteMethod(method) {
		return nil, nil, ""
	}
	switch req.BodyType {
	case "GRAPHQL":
		if method == http.MethodPost {
			return nil, &monitors.GraphQLInput{Query: req.Body}, ""
		}
		// HawkEye's GraphQL requests are POSTs; with another method the same document goes as text.
		b, _ := json.Marshal(map[string]string{"query": req.Body})
		s := string(b)
		return &s, nil, "application/json"
	case "JSON":
		return &req.Body, nil, "application/json"
	case "FORM":
		return &req.Body, nil, "application/x-www-form-urlencoded"
	}
	return &req.Body, nil, ""
}

// credentials moves basic auth or an Authorization header into the monitor's one credential, apart from the preview. Basic auth wins.
func (m *mapper) credentials(it *imports.Item, req *Request) {
	var auth *monitors.AuthInput
	secret := ""
	if b := req.BasicAuth; b != nil && (b.Username != "" || b.Password != "") {
		if b.Username != "" && b.Password != "" && !strings.Contains(b.Username, ":") &&
			utf8.RuneCountInString(b.Username) <= 200 && printable(b.Username) {
			auth, secret = &monitors.AuthInput{Type: checks.AuthBasic, Username: b.Username}, b.Password
		} else {
			// HawkEye's basic auth needs both parts. Often only the user name is set, and it is an API key: send the same header, all of it secret.
			auth = &monitors.AuthInput{Type: checks.AuthHeader, HeaderName: "Authorization"}
			secret = "Basic " + base64.StdEncoding.EncodeToString([]byte(b.Username+":"+b.Password))
		}
	}
	for _, h := range req.Headers {
		v := strings.TrimSpace(h.Value)
		if !strings.EqualFold(strings.TrimSpace(h.Key), "Authorization") || v == "" {
			continue
		}
		if auth != nil {
			it.Changes = append(it.Changes, imports.Change{Text: "An Authorization header is left out: HawkEye sends one credential, and it has another."})
			continue
		}
		scheme, token, _ := strings.Cut(v, " ")
		if token = strings.TrimSpace(token); strings.EqualFold(scheme, "Bearer") && token != "" {
			auth, secret = &monitors.AuthInput{Type: checks.AuthBearer}, token
		} else {
			auth, secret = &monitors.AuthInput{Type: checks.AuthHeader, HeaderName: "Authorization"}, v
		}
	}
	if auth == nil {
		return
	}
	if utf8.RuneCountInString(secret) > maxSecret || !printable(secret) {
		it.Paused, it.Monitor.Input.Paused = true, true
		it.Changes = append(it.Changes, imports.Change{
			Text: fmt.Sprintf("Its credential is left out and it starts paused: HawkEye takes up to %d characters without line breaks.", maxSecret)})
		return
	}
	it.Monitor.Input.Auth = auth
	it.Monitor.HasSecret = true
	m.s[it.Ref] = secret
}

const (
	maxSecret      = 2048 // characters in a monitor's credential
	maxHeaderValue = 1024 // bytes
)

// reservedHeaders are the ones monitors.Create refuses because HawkEye sets them. Authorization is handled by credentials.
var reservedHeaders = map[string]bool{
	"Host": true, "Content-Length": true, "Transfer-Encoding": true, "Connection": true, "Upgrade": true, "Te": true, "Trailer": true,
	"Keep-Alive": true, "Proxy-Authorization": true, "Proxy-Connection": true, "Accept-Encoding": true, "User-Agent": true, "Cookie2": true,
	"Expect": true,
}

var headerName = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]{1,100}$")

// headers adds the headers HawkEye can send, and a change for each one it can't.
func (m *mapper) headers(it *imports.Item, hs []KeyValue) {
	in := &it.Monitor.Input
	left := func(text string) { it.Changes = append(it.Changes, imports.Change{Text: text}) }
	for _, h := range hs {
		n := strings.TrimSpace(h.Key)
		canon := http.CanonicalHeaderKey(n)
		switch {
		case n == "" || canon == "Authorization":
		case reservedHeaders[canon]:
			left(fmt.Sprintf("Its %s header is left out: HawkEye sets that one itself.", canon))
		case !headerName.MatchString(n) || !printable(h.Value) || len(h.Value) > maxHeaderValue:
			left("A header is left out: HawkEye can't send its name or value.")
		case hasHeader(in.Headers, n):
			left("A header is left out: HawkEye sends each header once.")
		case len(in.Headers) == monitors.MaxHeaders:
			left(fmt.Sprintf("A header is left out: HawkEye sends up to %d.", monitors.MaxHeaders))
		default:
			in.Headers = append(in.Headers, checks.Header{Name: n, Value: h.Value})
		}
	}
}

func hasHeader(h []checks.Header, name string) bool {
	return slices.ContainsFunc(h, func(x checks.Header) bool { return strings.EqualFold(x.Name, name) })
}

// printable reports whether s can go in a header: no control characters but a tab.
func printable(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r == 0x7f || r < ' ' && r != '\t' })
}
