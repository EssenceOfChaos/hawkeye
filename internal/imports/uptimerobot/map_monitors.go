package uptimerobot

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"hawkeye/internal/checks"
	"hawkeye/internal/imports"
	"hawkeye/internal/monitors"
)

const (
	maxInterval = 86400 // HawkEye's longest check interval
	maxTimeout  = 30    // HawkEye's longest timeout
	maxName     = 100
)

// defaultCodes is UptimeRobot's default accepted status list: the same as HawkEye's default (any status below 400).
var defaultCodes = []string{"2xx", "3xx"}

func (m *mapper) monitor(mon Monitor) {
	switch mon.Type {
	case "HTTP", "KEYWORD":
		m.website(mon)
	default:
		m.other(mon)
	}
}

// base is what every kind of monitor shares: its name, interval, tags, pause state and alert settings. It returns the item with its draft
// and the changes so far; questions go in ask, to be asked once the item is added.
func (m *mapper) base(mon Monitor, r string, ask *[]func()) imports.Item {
	in := monitors.CreateInput{Name: name(mon), Paused: mon.Status == "PAUSED"}
	it := imports.Item{Ref: r, Kind: imports.KindMonitor, Name: mon.FriendlyName, Paused: in.Paused,
		Monitor: &imports.MonitorDraft{Tags: m.tags(mon), Destinations: []string{}}}
	interval := mon.Interval
	if mon.Type == "HEARTBEAT" {
		// A heartbeat's interval is the time between pings: exempt from the plan's minimum, and up to 30 days.
		if p := min(max(interval, monitors.MinPeriodSeconds), monitors.MaxPeriodSeconds); interval > 0 && p != interval {
			interval = p
			it.Changes = append(it.Changes, imports.Change{Text: fmt.Sprintf("Expects a ping every %s, the closest HawkEye allows.", seconds(p))})
		}
		if interval > 0 {
			in.CheckIntervalSeconds = &interval
		}
		it.Monitor.Input = in
		m.alerts(mon, &it)
		return it
	}
	if interval > maxInterval {
		interval = maxInterval
		it.Changes = append(it.Changes, imports.Change{Text: "Checked once a day, HawkEye's longest interval."})
	}
	min := m.t.Plan.MinimumCheckIntervalSeconds
	if dnsLeast := monitors.MinDNSIntervalSeconds; mon.Type == "DNS" && min < dnsLeast && interval > 0 && interval < dnsLeast {
		interval = dnsLeast
		it.Changes = append(it.Changes, imports.Change{Text: fmt.Sprintf("Checked every %s, HawkEye's shortest interval for DNS.", seconds(interval))})
	}
	if interval > 0 && interval < min {
		interval = min
		*ask = append(*ask, func() {
			m.p.Ask(imports.ReasonIntervalBelowPlan, r, "Some monitors check more often than your plan allows.",
				fmt.Sprintf("Check them every %s", seconds(min)))
		})
	}
	if interval > 0 {
		in.CheckIntervalSeconds = &interval
	}
	it.Monitor.Input = in
	m.alerts(mon, &it)
	return it
}

// website maps HTTP and KEYWORD monitors.
func (m *mapper) website(mon Monitor) { m.websiteWith(mon, imports.Change{}, nil) }

// websiteWith maps a website check, adding extra to its changes when it has text, and checking the response with assertions when given.
func (m *mapper) websiteWith(mon Monitor, extra imports.Change, assertions []checks.Assertion) {
	r := ref("monitor", mon.ID)
	var ask []func()
	it := m.base(mon, r, &ask)
	in := &it.Monitor.Input
	in.URL = strings.TrimSpace(mon.URL)

	method := "GET"
	switch {
	case mon.HTTPMethodType == nil || *mon.HTTPMethodType == "":
		m.madeGET = append(m.madeGET, r)
	case strings.EqualFold(*mon.HTTPMethodType, "QUERY"):
		ask = append(ask, func() {
			m.p.Ask(imports.ReasonMethodQuery, r, "Some monitors send QUERY requests, which HawkEye doesn't.", "Send GET instead")
		})
	default:
		method = strings.ToUpper(*mon.HTTPMethodType)
	}
	in.Method = &method

	switch {
	case mon.HTTPUsername == "" && mon.HTTPPassword == "", mon.AuthType == "NONE", mon.AuthType == "":
		// UptimeRobot's default is HTTP_BASIC with nothing filled in: no authentication.
	case mon.AuthType == "HTTP_BASIC":
		in.Auth = &monitors.AuthInput{Type: "basic", Username: mon.HTTPUsername}
		m.secret(it.Monitor, r, mon.HTTPPassword)
	case mon.AuthType == "BEARER":
		in.Auth = &monitors.AuthInput{Type: "bearer"}
		m.secret(it.Monitor, r, mon.HTTPPassword)
	default: // DIGEST, which HawkEye can't send
		ask = append(ask, func() {
			m.p.Ask(imports.ReasonDigestAuth, r, "Some monitors sign in with digest authentication, which HawkEye doesn't support. Without it their checks will likely fail.",
				"Move them without the password")
		})
	}

	if mon.Type == "KEYWORD" && mon.KeywordValue != "" {
		// The names are opposite: ALERT_EXISTS alerts when the text is there, so the check is that it is not.
		kind := "body_contains"
		if mon.KeywordType != nil && *mon.KeywordType == "ALERT_EXISTS" {
			kind = "body_not_contains"
		}
		in.Assertions = []checks.Assertion{{Type: kind, Value: mon.KeywordValue, IgnoreCase: mon.KeywordCaseType == 1}}
	}
	if len(assertions) > 0 {
		in.Assertions = assertions
	}

	if codes := mon.SuccessHTTPResponseCodes; len(codes) > 0 && !sameSet(codes, defaultCodes) {
		if len(codes) > checks.MaxStatusCodes {
			codes = codes[:checks.MaxStatusCodes]
			ask = append(ask, func() {
				m.p.Ask(imports.ReasonStatusCodeList, r, fmt.Sprintf("Some monitors accept more than %d status codes; HawkEye takes up to %d.",
					checks.MaxStatusCodes, checks.MaxStatusCodes), fmt.Sprintf("Keep the first %d", checks.MaxStatusCodes))
			})
		}
		in.ExpectedStatusCodes = slices.Clone(codes)
	}

	in.Headers = headers(mon.CustomHTTPHeaders)
	if body, ctype := requestBody(mon); body != nil {
		in.Body = body
		if !hasHeader(in.Headers, "Content-Type") {
			in.Headers = append(in.Headers, checks.Header{Name: "Content-Type", Value: ctype})
		}
	}

	if mon.Timeout > 0 {
		timeout := mon.Timeout
		limit := maxTimeout
		if in.CheckIntervalSeconds != nil && *in.CheckIntervalSeconds/2 < limit {
			limit = *in.CheckIntervalSeconds / 2
		}
		if timeout > limit {
			timeout = limit
			it.Changes = append(it.Changes, imports.Change{Reason: imports.ReasonTimeoutCapped,
				Text: fmt.Sprintf("Waits %d seconds for an answer, HawkEye's longest for this interval.", timeout)})
		}
		in.TimeoutSeconds = &timeout
	}

	if !mon.FollowRedirections {
		it.Changes = append(it.Changes, imports.Change{Reason: imports.ReasonRedirectsOff, Text: "HawkEye always follows redirects."})
	}
	if !mon.CheckSSLErrors {
		m.sslNoted = append(m.sslNoted, r)
	}
	if cfg, err := mon.config(); err == nil && mon.SSLExpirationReminder && len(cfg.SSLExpirationPeriodDays) > 0 {
		it.Changes = append(it.Changes, imports.Change{Reason: imports.ReasonSSLReminderDays,
			Text: "HawkEye warns 30, 14, 7 and 1 days before a certificate expires, not on the days you chose."})
	}
	switch mon.ResponseTimeThresholdMode {
	case "manual":
		if ms := mon.ResponseTimeThreshold; ms >= 100 && ms <= 60000 {
			in.SlowThresholdMs = &ms
		}
	case "auto":
		it.Changes = append(it.Changes, imports.Change{Text: "UptimeRobot's automatic slow-response limit doesn't move; set one on the monitor if you want it."})
	}

	if extra.Text != "" {
		it.Changes = append([]imports.Change{extra}, it.Changes...)
	}
	m.finish(it, ask)
}

// other maps every type that isn't a website check.
func (m *mapper) other(mon Monitor) {
	switch mon.Type {
	case "PING":
		m.ping(mon)
	case "PORT":
		m.port(mon)
	case "HEARTBEAT":
		m.heartbeat(mon)
	case "DNS":
		m.dns(mon)
	case "API":
		m.api(mon)
	case "UDP":
		m.cantMove(mon, imports.ReasonMonitorTypeUDP, "HawkEye doesn't check UDP ports.")
	case "VISUAL_COMPARISON":
		m.cantMove(mon, imports.ReasonMonitorTypeVisual, "HawkEye doesn't compare how pages look.")
	case "THIRD_PARTY_SERVICE":
		m.cantMove(mon, imports.ReasonMonitorTypeThirdPty, "HawkEye doesn't follow other services' status pages.")
	default:
		m.cantMove(mon, "", fmt.Sprintf("HawkEye has no %s monitors.", mon.Type))
	}
}

func (m *mapper) cantMove(mon Monitor, reason imports.Reason, text string) {
	m.add(imports.Item{Ref: ref("monitor", mon.ID), Kind: imports.KindMonitor, Name: mon.FriendlyName, Outcome: imports.OutcomeCantMove,
		Changes: []imports.Change{{Reason: reason, Text: text}}})
}

// finish adds the item, then asks its queued questions (Ask changes only items already added).
func (m *mapper) finish(it imports.Item, ask []func()) {
	m.add(it)
	for _, a := range ask {
		a()
	}
}

// ping offers a website check of the host: HawkEye doesn't send pings.
func (m *mapper) ping(mon Monitor) {
	r := ref("monitor", mon.ID)
	var ask []func()
	it := m.base(mon, r, &ask)
	it.Monitor.Input.URL = "https://" + host(mon.URL)
	ask = append(ask, func() {
		m.p.Ask(imports.ReasonPing, r, "HawkEye doesn't send pings. A website check of the same address tells you the server answers.",
			"Check the website instead")
	})
	m.finish(it, ask)
}

// port maps a port check to a TCP monitor, or offers a website check for the web ports.
func (m *mapper) port(mon Monitor) {
	r := ref("monitor", mon.ID)
	if mon.PortAlertCondition != nil && strings.EqualFold(*mon.PortAlertCondition, "OPEN") {
		m.cantMove(mon, imports.ReasonPortAlertWhenOpen, "HawkEye alerts when a port stops accepting connections, not when it opens.")
		return
	}
	port := 0
	if mon.Port != nil {
		port = *mon.Port
	}
	var ask []func()
	switch {
	case port == 80 || port == 443:
		it := m.base(mon, r, &ask)
		scheme := "http://"
		if port == 443 {
			scheme = "https://"
		}
		it.Monitor.Input.URL = scheme + host(mon.URL)
		ask = append(ask, func() {
			m.p.Ask(imports.ReasonPortNotSupported, r, "Some monitors watch a web port. HawkEye checks those as websites, which also confirms the server answers.",
				"Check the website instead")
		})
		m.finish(it, ask)
	case !checks.IsTCPPort(port):
		m.cantMove(mon, imports.ReasonPortNotSupported, fmt.Sprintf("HawkEye doesn't check port %d.", port))
	case !m.t.Plan.TCPEnabled:
		// Create refuses TCP monitors on plans without them, so there is nothing to prepare.
		m.cantMove(mon, imports.ReasonPortNeedsPlan, "Port checks come with a paid plan; move it after you upgrade.")
	default:
		it := m.base(mon, r, &ask)
		in := &it.Monitor.Input
		in.Type, in.URL, in.TCPPort = "tcp", host(mon.URL), &port
		m.finish(it, ask)
	}
}

// heartbeat moves a cron job check. It starts paused: the job pings UptimeRobot until someone gives it HawkEye's address.
func (m *mapper) heartbeat(mon Monitor) {
	r := ref("monitor", mon.ID)
	var ask []func()
	it := m.base(mon, r, &ask)
	in := &it.Monitor.Input
	in.Type, in.Paused, it.Paused = "heartbeat", true, true
	if mon.GracePeriod > 0 {
		grace := min(max(mon.GracePeriod, monitors.MinGraceSeconds), monitors.MaxGraceSeconds)
		if grace != mon.GracePeriod {
			it.Changes = append(it.Changes, imports.Change{Text: fmt.Sprintf("Allows %s late, the closest HawkEye allows.", seconds(grace))})
		}
		in.GraceSeconds = &grace
	}
	it.Changes = append(it.Changes, imports.Change{Text: "Your job needs HawkEye's ping address; the monitor starts paused until you change it."})
	m.finish(it, ask)
}

// dns makes one HawkEye monitor per record type, since a HawkEye DNS monitor checks one record type.
func (m *mapper) dns(mon Monitor) {
	cfg, _ := mon.config()
	types := make([]string, 0, len(cfg.DNSRecords))
	for t := range cfg.DNSRecords {
		types = append(types, t)
	}
	sort.Slice(types, func(i, j int) bool { return dnsOrder(types[i]) < dnsOrder(types[j]) })
	if len(types) == 0 {
		m.cantMove(mon, imports.ReasonDNSRecordType, "It doesn't name a record to check.")
		return
	}
	for _, t := range types {
		r := fmt.Sprintf("%s:%s", ref("monitor", mon.ID), strings.ToLower(t))
		upper := strings.ToUpper(t)
		if !slices.Contains(checks.RecordTypes, upper) {
			m.add(imports.Item{Ref: r, Kind: imports.KindMonitor, Name: mon.FriendlyName + " (" + upper + ")", Outcome: imports.OutcomeCantMove,
				Changes: []imports.Change{{Reason: imports.ReasonDNSRecordType, Text: fmt.Sprintf("HawkEye doesn't check %s records.", upper)}}})
			continue
		}
		var ask []func()
		it := m.base(mon, r, &ask)
		it.Name = mon.FriendlyName + " (" + upper + ")"
		in := &it.Monitor.Input
		in.Name = truncate(in.Name, maxName-len(upper)-3) + " (" + upper + ")"
		in.Type, in.URL, in.DNSRecordType = "dns", host(mon.URL), &upper
		values := cfg.DNSRecords[t]
		switch len(values) {
		case 0:
		case 1:
			v := values[0]
			if upper == "MX" { // UptimeRobot writes the priority first; HawkEye checks the host
				f := strings.Fields(v)
				if len(f) > 0 {
					v = f[len(f)-1]
				}
			}
			if norm, bad := checks.NormalizeDNSExpected(upper, v); bad == "" && norm != "" {
				in.DNSExpected = &norm
			} else {
				it.Changes = append(it.Changes, imports.Change{Text: fmt.Sprintf("The expected answer %q doesn't move; HawkEye alerts when the answer changes.", values[0])})
			}
		default:
			it.Changes = append(it.Changes, imports.Change{Text: "HawkEye checks one expected answer; it alerts when the set of answers changes."})
		}
		m.finish(it, ask)
	}
}

func dnsOrder(t string) int {
	if i := slices.Index(checks.RecordTypes, strings.ToUpper(t)); i >= 0 {
		return i
	}
	return len(checks.RecordTypes)
}

// api moves an API monitor's request as a website check, and its response checks as JSON path assertions when all of them can move: every
// comparison has a HawkEye operator, every path is one HawkEye reads, and all must pass (AND, or a single check). Otherwise none move, and a
// change says which part didn't, so the person adds them by hand.
func (m *mapper) api(mon Monitor) {
	cfg, _ := mon.config()
	a := cfg.APIAssertions
	if a == nil || len(a.Checks) == 0 {
		m.websiteWith(mon, imports.Change{}, nil)
		return
	}
	as, why := apiAssertions(a)
	if why != "" {
		m.websiteWith(mon, imports.Change{Reason: imports.ReasonAPIAssertions,
			Text: "Its response checks don't move (" + why + "); add them as assertions on the monitor."}, nil)
		return
	}
	m.websiteWith(mon, imports.Change{}, as)
}

// apiOperators are the UptimeRobot comparisons HawkEye has, and the operator each becomes; the last two take no value.
var apiOperators = map[string]string{
	"equals": checks.OpEquals, "not_equals": checks.OpNotEquals, "contains": checks.OpContains,
	"greater_than": checks.OpGreaterThan, "less_than": checks.OpLessThan,
	"is_not_null": checks.OpExists, "is_null": checks.OpNotExists,
}

// apiAssertions maps every check, or returns why they can't all move.
func apiAssertions(a *APIAssertions) ([]checks.Assertion, string) {
	if len(a.Checks) > 1 && !strings.EqualFold(a.Logic, "AND") {
		return nil, "HawkEye needs every check to pass; these use " + strings.ToUpper(a.Logic) + " logic"
	}
	if len(a.Checks) > monitors.MaxAssertions {
		return nil, fmt.Sprintf("HawkEye takes up to %d", monitors.MaxAssertions)
	}
	var out []checks.Assertion
	var missing []string
	for _, c := range a.Checks {
		op, ok := apiOperators[c.Comparison]
		if !ok {
			if !slices.Contains(missing, c.Comparison) {
				missing = append(missing, c.Comparison)
			}
			continue
		}
		path := strings.TrimSpace(c.Property)
		if checks.ValidatePath(path) != nil || len(path) > 200 {
			return nil, fmt.Sprintf("HawkEye can't read the path %s", path)
		}
		as := checks.Assertion{Type: checks.AssertJSONPath, Path: path, Operator: op}
		if op != checks.OpExists && op != checks.OpNotExists {
			as.Value = targetText(c.Target)
			if utf8.RuneCountInString(as.Value) > 1000 {
				return nil, "a value is longer than HawkEye's 1000 characters"
			}
			if slices.Contains(checks.NumberOperators, op) {
				if _, ok := checks.ParseNumber(as.Value); !ok {
					return nil, fmt.Sprintf("%s compares with %q, which isn't a number", path, as.Value)
				}
			}
		}
		out = append(out, as)
	}
	if len(missing) > 0 {
		return nil, "HawkEye has no " + strings.Join(missing, " or ") + " comparison"
	}
	return out, ""
}

// targetText writes a check's target the way HawkEye's rules hold values: strings as they are, anything else as JSON (5, 2.5, true).
func targetText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// host is a monitor's address without a scheme, path or trailing dot.
func host(s string) string {
	s = strings.TrimSpace(s)
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		return u.Hostname()
	}
	if i := strings.IndexAny(s, "/:"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSuffix(s, ".")
}

// secret keeps a check's password or token apart from the preview.
func (m *mapper) secret(d *imports.MonitorDraft, r, value string) {
	m.s[r] = value
	d.HasSecret = true
}

// tags are the import's own tag, the monitor's UptimeRobot tags and its group, by name.
func (m *mapper) tags(mon Monitor) []string {
	out := []string{ImportTag}
	for _, t := range mon.Tags {
		if t.Name != "" && !slices.Contains(out, t.Name) {
			out = append(out, t.Name)
		}
	}
	if g := m.groups[mon.GroupID]; g != "" && !slices.Contains(out, g) {
		out = append(out, g)
	}
	return out
}

func name(mon Monitor) string {
	n := strings.TrimSpace(mon.FriendlyName)
	if n == "" {
		n = strings.TrimSpace(mon.URL)
	}
	return truncate(n, maxName)
}

// truncate cuts s to at most n characters.
func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func headers(h map[string]string) []checks.Header {
	if len(h) == 0 {
		return nil
	}
	out := make([]checks.Header, 0, len(h))
	for k, v := range h {
		out = append(out, checks.Header{Name: k, Value: v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func hasHeader(h []checks.Header, name string) bool {
	return slices.ContainsFunc(h, func(x checks.Header) bool { return strings.EqualFold(x.Name, name) })
}

// requestBody is the body UptimeRobot sends and its content type: RAW_JSON as JSON, KEY_VALUE form-encoded.
func requestBody(mon Monitor) (*string, string) {
	if mon.PostValueType == nil || len(mon.PostValueData) == 0 || string(mon.PostValueData) == "null" {
		return nil, ""
	}
	switch *mon.PostValueType {
	case "KEY_VALUE":
		var kv map[string]any
		if json.Unmarshal(mon.PostValueData, &kv) != nil {
			return nil, ""
		}
		v := url.Values{}
		for k, x := range kv {
			v.Set(k, fmt.Sprint(x))
		}
		s := v.Encode()
		return &s, "application/x-www-form-urlencoded"
	default: // RAW_JSON: a JSON value, or a string holding one
		var s string
		if json.Unmarshal(mon.PostValueData, &s) != nil {
			s = string(mon.PostValueData)
		}
		return &s, "application/json"
	}
}

func sameSet(a, b []string) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

func seconds(s int) string {
	switch {
	case s%86400 == 0:
		return plural(s/86400, "day")
	case s%3600 == 0:
		return plural(s/3600, "hour")
	case s%60 == 0:
		return plural(s/60, "minute")
	}
	return plural(s, "second")
}
