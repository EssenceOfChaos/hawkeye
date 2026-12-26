package checkly

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"hawkeye/internal/checks"
	"hawkeye/internal/imports"
	"hawkeye/internal/monitors"
)

// apart is what a request keeps out of the preview: the credential that moves with the monitor, and what is left for the person to add.
type apart struct {
	taken   bool // the monitor's one credential is spoken for, moved or not
	auth    *monitors.AuthInput
	secret  string
	changes []imports.Change
	steps   []string
}

// leave notes a part that is left out. names are the locked or secret variables it uses, if any; step is what the person must do.
func (p *apart) leave(names, text, step string) {
	c := imports.Change{Text: text}
	if names != "" {
		c.Reason = imports.ReasonSecretVariable
	}
	p.changes = append(p.changes, c)
	p.steps = append(p.steps, step)
}

// put adds it all to the item, which starts paused when something is left to do.
func (p *apart) put(m *mapper, it *imports.Item) {
	it.Changes = append(it.Changes, p.changes...)
	if p.auth != nil {
		it.Monitor.Input.Auth, it.Monitor.HasSecret = p.auth, true
		m.s[it.Ref] = p.secret
	}
	if len(p.steps) > 0 {
		it.Paused, it.Monitor.Input.Paused = true, true
		it.Monitor.ToDo = strings.Join(p.steps, "; ") + ", then resume the monitor."
	}
}

// withValue ends a step with the variables it needs.
func withValue(step, names string) string {
	if names == "" {
		return step
	}
	return step + ", with the value of " + names
}

// credential is one way a request signs in, with its texts still marked.
type credential struct {
	what  string // "bearer token", "X-Api-Key header"
	enter string // the step when only its value is missing; %s is the variables
	add   string // the step when it is left out whole
	names string
	lost  bool // a value isn't there
	auth  monitors.AuthInput
	value string
}

// sign gives the monitor's one credential to the first that asks. A second one is left out.
func (p *apart) sign(c credential) {
	switch {
	case p.taken:
		p.leave(c.names, fmt.Sprintf("Its %s is left out: HawkEye keeps one credential for a monitor, and it has another.", c.what), withValue(c.add, c.names))
	case c.lost: // monitors.Create refuses a credential without its value
		p.leave(c.names, fmt.Sprintf("Its %s is left out: Checkly doesn't give the value of %s.", c.what, c.names), fmt.Sprintf(c.enter, c.names))
	case utf8.RuneCountInString(c.value) > maxSecret || !printable(c.value):
		p.leave(c.names, fmt.Sprintf("Its %s is left out: HawkEye takes up to %d characters without line breaks.", c.what, maxSecret), withValue(c.add, c.names))
	default:
		p.auth, p.secret = &c.auth, c.value
	}
	p.taken = true
}

// fillIn returns the check with its variables filled in and its credentials taken out, or false when it can't move, which it then lists.
// Nothing looks at a request before this.
func (m *mapper) fillIn(c Check) (Check, *apart, bool) {
	req := *c.Request
	c.Request = &req
	f, p := &filler{vars: newVars(m.a.Variables, c.Variables)}, &apart{}
	req.Assertions = f.assertions(req.Assertions)

	noTarget := "" // what can't be left out, when it would have to be
	switch c.Type {
	case "API", "URL":
		method := f.mark(req.Method)
		address, user, ok := f.address(p, &req)
		f.signIn(p, &req, user)
		req.Method, req.URL, req.QueryParameters = method, address, nil
		if f.hides(method) {
			noTarget = "request method"
		} else if !ok {
			noTarget = "address"
		}
		if sendsBody(&req) {
			body := f.mark(req.Body)
			if names := f.names(body); names != "" {
				p.leave(names, fmt.Sprintf("Its body is sent without %s: a locked or secret value isn't shown in HawkEye.", names),
					"enter the value of "+names+" in its body")
			}
			req.Body = f.strip(body)
			if strings.TrimSpace(req.Body) == "" {
				req.Body = ""
			}
		}
	default:
		hosts := []*string{&req.Hostname, &req.Query}
		if req.SSLConfig != nil {
			cfg := *req.SSLConfig
			req.SSLConfig = &cfg
			hosts = append(hosts, &cfg.Hostname)
		}
		for _, h := range hosts {
			if *h = f.mark(*h); f.hides(*h) {
				noTarget = "address"
			}
		}
	}
	switch {
	case len(f.unknown) > 0:
		m.cantMove(c, imports.ReasonUnknownVariable, f.whyUnknown(slices.Contains(m.a.Refused, ListVariables)))
		return c, nil, false
	case noTarget != "":
		m.cantMove(c, imports.ReasonSecretVariable, fmt.Sprintf("Its %s uses a locked or secret variable, so there is nothing to show or check.", noTarget))
		return c, nil, false
	}
	return c, p, true
}

// assertions fills in ordinary variables. An assertion using any other is emptied, so that nothing matches it, and is listed as dropped.
func (f *filler) assertions(as []Assertion) []Assertion {
	out := slices.Clone(as)
	for i := range out {
		a := &out[i]
		known := len(f.unknown)
		target, property, regex := f.mark(string(a.Target)), f.mark(a.Property), f.mark(a.Regex)
		if len(f.unknown) > known || f.hides(target+property+regex) {
			f.unknown = f.unknown[:known]
			*a = Assertion{Source: a.Source, unfilled: true}
			continue
		}
		a.Target, a.Property, a.Regex = text(target), property, regex
	}
	return out
}

// address is the URL to show, with its query parameters, and the marked user name and password it holds. ok is false when its host is hidden.
func (f *filler) address(p *apart, req *Request) (shown, user string, ok bool) {
	// The part after # is never sent.
	whole, _, _ := strings.Cut(f.mark(strings.TrimSpace(req.URL)), "#")
	base, query, _ := strings.Cut(whole, "?")
	scheme, rest, found := strings.Cut(base, "://")
	if !found {
		return f.strip(whole), "", !f.hides(base)
	}
	host, path := rest, ""
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		host, path = rest[:i], rest[i:]
	}
	if i := strings.LastIndexByte(host, '@'); i >= 0 {
		user, host = host[:i], host[i+1:]
	}
	if f.hides(scheme + host) {
		return "", "", false
	}
	if names := f.names(path); names != "" {
		p.leave(names, fmt.Sprintf("Its address is moved without %s: a locked or secret value isn't shown in HawkEye.", names),
			"enter the value of "+names+" in its address")
	}
	var pairs []string
	for _, pair := range strings.Split(query, "&") {
		name, value, _ := strings.Cut(pair, "=")
		if plain, err := url.QueryUnescape(name); err == nil {
			name = plain
		}
		if pair != "" && !f.leaveParameter(p, name, value, false) {
			pairs = append(pairs, pair)
		}
	}
	for _, kv := range req.QueryParameters {
		name, value := f.mark(kv.Key), f.mark(kv.Value)
		if name != "" && !f.leaveParameter(p, name, value, kv.Locked) {
			pairs = append(pairs, url.QueryEscape(name)+"="+url.QueryEscape(value))
		}
	}
	shown = scheme + "://" + host + f.strip(path)
	if len(pairs) > 0 {
		shown += "?" + strings.Join(pairs, "&")
	}
	return shown, user, true
}

// leaveParameter leaves out a query parameter that holds a credential, and reports whether it did. HawkEye shows a monitor's address.
func (f *filler) leaveParameter(p *apart, name, value string, locked bool) bool {
	names := f.names(name, value)
	if names == "" && (value == "" || !locked && !namesCredential(name)) {
		return false
	}
	what, step := "A query parameter", "add a query parameter to its address"
	if !f.hides(name) {
		name = truncate(name, maxName)
		what, step = "Its "+name+" query parameter", "add the "+name+" query parameter to its address"
	}
	p.leave(names, what+" is left out: it holds a credential, and HawkEye shows a monitor's address.", withValue(step, names))
	return true
}

// signIn picks the monitor's credential: basic auth, then Authorization, then a user name and password in the address, then the first other
// header that holds one. The headers left in req are the ones the preview may show.
func (f *filler) signIn(p *apart, req *Request, user string) {
	if b := req.BasicAuth; b != nil && (b.Username != "" || b.Password != "") {
		c := f.basic(f.mark(b.Username), f.mark(b.Password), false)
		c.what, c.enter, c.add = "basic auth", "add its basic auth, with the value of %s", "add its basic auth"
		p.sign(c)
	}
	var shown []KeyValue
	var others []credential
	seen := map[string]bool{}
	for _, h := range req.Headers {
		name, value := strings.TrimSpace(f.mark(h.Key)), f.mark(h.Value)
		canon := http.CanonicalHeaderKey(name)
		names := f.names(name, value)
		switch {
		case name == "" || canon == "Authorization" && strings.TrimSpace(value) == "":
		case f.hides(name):
			p.leave(names, "A header is left out: its name uses a locked or secret variable.", withValue("add a header", names))
		case reservedHeaders[canon] || !headerName.MatchString(name): // headers lists these, whatever they hold
			shown = append(shown, KeyValue{Key: name})
		case seen[canon]:
			p.changes = append(p.changes, imports.Change{Text: "A header is left out: HawkEye sends each header once."})
		case canon == "Authorization":
			p.sign(f.authorization(value))
		case names != "" || value != "" && (h.Locked || namesCredential(name)):
			full, lost := f.reveal(value)
			others = append(others, credential{what: name + " header", enter: "enter the value of %s in its " + name + " header",
				add: "add its " + name + " header", names: names, lost: lost, value: strings.TrimSpace(full),
				auth: monitors.AuthInput{Type: checks.AuthHeader, HeaderName: name}})
		default:
			shown = append(shown, KeyValue{Key: name, Value: value})
		}
		seen[canon] = true
	}
	if user != "" {
		name, password, _ := strings.Cut(user, ":")
		c := f.basic(name, password, true)
		c.what, c.enter = "address's user name and password", "add its basic auth, with the value of %s"
		c.add = "check how it signs in: the user name and password in its address are left out"
		p.sign(c)
	}
	for _, c := range others {
		p.sign(c)
	}
	req.Headers, req.BasicAuth = shown, nil
}

// basic is basic auth from marked texts, percent-encoded when they come from an address.
func (f *filler) basic(name, password string, encoded bool) credential {
	c := credential{names: f.names(name, password)}
	user, lostUser := f.reveal(name)
	pass, lostPass := f.reveal(password)
	c.lost = lostUser || lostPass
	if encoded {
		user, pass = unescape(user), unescape(pass)
	}
	if user != "" && pass != "" && !f.hides(name) && !strings.Contains(user, ":") && utf8.RuneCountInString(user) <= 200 && printable(user) {
		c.auth, c.value = monitors.AuthInput{Type: checks.AuthBasic, Username: user}, pass
		return c
	}
	// HawkEye's basic auth needs both parts, and shows the user name. Often only the user name is set, and it is an API key: send the same
	// header, all of it secret.
	c.auth = monitors.AuthInput{Type: checks.AuthHeader, HeaderName: "Authorization"}
	c.value = "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))
	return c
}

func unescape(s string) string {
	if out, err := url.PathUnescape(s); err == nil {
		return out
	}
	return s
}

func (f *filler) authorization(marked string) credential {
	full, lost := f.reveal(marked)
	c := credential{what: "Authorization header", enter: "enter the value of %s in its Authorization header", add: "add its Authorization header",
		names: f.names(marked), lost: lost, value: strings.TrimSpace(full), auth: monitors.AuthInput{Type: checks.AuthHeader, HeaderName: "Authorization"}}
	if scheme, token, _ := strings.Cut(c.value, " "); strings.EqualFold(scheme, "Bearer") && (lost || strings.TrimSpace(token) != "") {
		c.what, c.enter = "bearer token", "enter the value of %s as its bearer token"
		c.auth, c.value = monitors.AuthInput{Type: checks.AuthBearer}, strings.TrimSpace(token)
	}
	return c
}
