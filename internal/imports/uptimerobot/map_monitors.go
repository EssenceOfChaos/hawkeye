package uptimerobot

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"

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
	if interval > maxInterval {
		interval = maxInterval
		it.Changes = append(it.Changes, imports.Change{Text: "Checked once a day, HawkEye's longest interval."})
	}
	if min := m.t.Plan.MinimumCheckIntervalSeconds; interval > 0 && interval < min {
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
	return it
}

// website maps HTTP and KEYWORD monitors.
func (m *mapper) website(mon Monitor) {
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

	m.add(it)
	for _, a := range ask {
		a()
	}
}

// other maps every other type; Task 6 of the build plan fills it in.
func (m *mapper) other(mon Monitor) {
	m.add(imports.Item{Ref: ref("monitor", mon.ID), Kind: imports.KindMonitor, Name: mon.FriendlyName, Outcome: imports.OutcomeCantMove,
		Changes: []imports.Change{{Text: fmt.Sprintf("HawkEye has no %s monitors.", mon.Type)}}})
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
	if r := []rune(n); len(r) > maxName {
		n = string(r[:maxName])
	}
	return n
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
	case s%3600 == 0:
		return plural(s/3600, "hour")
	case s%60 == 0:
		return plural(s/60, "minute")
	}
	return plural(s, "second")
}
