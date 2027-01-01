package checkly

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	"hawkeye/internal/checks"
	"hawkeye/internal/cronschedule"
	"hawkeye/internal/imports"
	"hawkeye/internal/monitors"
	"hawkeye/internal/publichost"
)

const maxName = 100

// check maps one check, or lists it with why it can't move.
func (m *mapper) check(c Check) {
	switch c.Type {
	case "BROWSER", "PLAYWRIGHT", "AGENTIC":
		m.cantMove(c, imports.ReasonMonitorTypeBrowser, "HawkEye doesn't have browser checks today. Keep this one in Checkly for now.")
		return
	case "MULTI_STEP":
		m.cantMove(c, imports.ReasonMonitorTypeMultistep,
			"Multi-step checks are scripts, which don't move. Rebuild it by hand as a HawkEye multi-step API check.")
		return
	case "API", "URL", "TCP", "DNS", "SSL", "ICMP", "HEARTBEAT":
	default:
		text := "HawkEye doesn't have this kind of check."
		if c.Type != "" {
			text = fmt.Sprintf("HawkEye has no %s checks.", c.Type)
		}
		m.cantMove(c, imports.ReasonMonitorTypeOther, text)
		return
	}
	switch g, _ := m.group(c); {
	case c.Type == "HEARTBEAT" && c.Heartbeat == nil,
		c.Type != "HEARTBEAT" && c.Request == nil,
		c.Type == "SSL" && c.Request.SSLConfig == nil:
		m.cantMove(c, "", "Checkly didn't say what it checks.")
	case c.ShouldFail && c.Type != "API" && c.Type != "URL": // on those two it only lets error statuses pass (statusCodes)
		m.cantMove(c, imports.ReasonShouldFail, "It is set to pass when the check fails, which HawkEye can't do.")
	case c.HasScript() || g.HasScript():
		m.cantMove(c, imports.ReasonCheckScript, "It runs a script before or after its request, which HawkEye doesn't do.")
	case len(c.PrivateLocations) > 0:
		m.cantMove(c, imports.ReasonPrivateLocation,
			"It runs from a private location. HawkEye has private locations too: set one up, then add this check on it by hand.")
	default:
		m.movable(c)
	}
}

func (m *mapper) movable(c Check) {
	if c.Type == "HEARTBEAT" {
		m.heartbeat(c)
		return
	}
	c, p, ok := m.fillIn(c)
	if !ok {
		return
	}
	switch c.Type {
	case "API", "URL":
		m.website(c, p)
	case "TCP":
		m.tcp(c)
	case "DNS":
		m.dns(c)
	case "SSL":
		m.ssl(c)
	case "ICMP":
		m.siteInstead(c, c.Request.Hostname, 443, imports.ReasonPing,
			"HawkEye doesn't send pings. A website check of the same address tells you the server answers.")
	}
}

// group is the check's group. known is false when it has one that couldn't be read.
func (m *mapper) group(c Check) (g Group, known bool) {
	if c.GroupID == nil {
		return Group{Activated: true}, true
	}
	g, known = m.groups[*c.GroupID]
	return g, known
}

// paused reports whether a check is off, on its own or through its group. A group that couldn't be read counts as off.
func (m *mapper) paused(c Check) bool {
	g, _ := m.group(c)
	return !c.Activated || !g.Activated
}

func (m *mapper) cantMove(c Check, reason imports.Reason, text string) {
	it := imports.Item{Ref: ref("monitor", c.ID), Kind: imports.KindMonitor, Name: name(c), Outcome: imports.OutcomeCantMove,
		Changes: []imports.Change{{Reason: reason, Text: text}}}
	if (reason == imports.ReasonMonitorTypeBrowser || reason == imports.ReasonMonitorTypeMultistep) && !m.paused(c) {
		it.MonthlyRuns = monthlyRuns(c)
	}
	m.add(it)
}

func (m *mapper) cantReach(c Check, text string) { m.cantMove(c, imports.ReasonURLRefused, text) }

// draft is what every kind of monitor shares: its name, tags and pause state.
func (m *mapper) draft(c Check) imports.Item {
	g, known := m.group(c)
	in := monitors.CreateInput{Name: truncate(name(c), maxName), Paused: m.paused(c)}
	it := imports.Item{Ref: ref("monitor", c.ID), Kind: imports.KindMonitor, Name: name(c), Paused: in.Paused,
		Monitor: &imports.MonitorDraft{Input: in, Tags: tags(c, g), Destinations: m.destinations(c)}}
	if !known {
		it.Changes = append(it.Changes, imports.Change{
			Text: "Its group couldn't be read, so it starts paused: check that the group is on in Checkly and runs no script, then resume it."})
	}
	if (c.Muted || g.Muted) && !in.Paused && c.Type != "HEARTBEAT" { // heartbeats start paused
		it.Changes = append(it.Changes, imports.Change{Text: "It is muted in Checkly. HawkEye has no mute, so it will alert."})
	}
	return it
}

// base is the draft of a monitor HawkEye checks itself, with its interval and regions. writes says its request may change data. Questions go
// in ask, to be asked once the item is added.
func (m *mapper) base(c Check, writes bool, ask *[]func()) imports.Item {
	m.checked = true
	it := m.draft(c)
	least, interval := max(m.t.Plan.MinimumCheckIntervalSeconds, monitors.MinIntervalSeconds), c.interval()
	switch {
	case interval == 0:
		interval = max(monitors.DefaultIntervalSeconds, least)
		if writes {
			interval = max(interval, monitors.MinWriteIntervalSeconds)
		}
		it.Changes = append(it.Changes, imports.Change{
			Text: fmt.Sprintf("Checkly didn't say how often it runs, so it is checked every %s.", seconds(interval))})
	case interval > monitors.MaxIntervalSeconds:
		interval = monitors.MaxIntervalSeconds
		it.Changes = append(it.Changes, imports.Change{Text: "Checked once a day, HawkEye's longest interval."})
	case writes && interval < monitors.MinWriteIntervalSeconds && least < monitors.MinWriteIntervalSeconds:
		// The plan allows it, so what is left to ask is whether the request is safe to repeat that often.
		safe := true
		it.Monitor.Input.RepeatSafe = &safe
		if fastest := max(least, monitors.MinRepeatSafeIntervalSeconds); interval < fastest {
			interval = fastest
			it.Changes = append(it.Changes, imports.Change{Reason: imports.ReasonWriteInterval,
				Text: fmt.Sprintf("Checked every %s at most, because its request changes data.", seconds(fastest))})
		}
		// The page picks the recommended answer in advance, and only the person can say a request is safe to repeat: so slowing it is recommended.
		*ask = append(*ask, func() {
			m.p.Ask(imports.ReasonWriteInterval, it.Ref,
				"Some checks change data (POST, PUT, PATCH or DELETE) more often than every 5 minutes. Are their requests safe to repeat that often?",
				"They're safe to repeat: keep their speed, up to every minute",
				imports.Option{Value: imports.OptionSlow, Label: "Check them every 5 minutes", Recommended: true})
		})
	}
	if dnsLeast := monitors.MinDNSIntervalSeconds; c.Type == "DNS" && least < dnsLeast && interval < dnsLeast {
		interval = dnsLeast
		it.Changes = append(it.Changes, imports.Change{Text: fmt.Sprintf("Checked every %s, HawkEye's shortest interval for DNS.", seconds(interval))})
	}
	if interval < least {
		interval = least
		*ask = append(*ask, func() {
			m.p.Ask(imports.ReasonIntervalBelowPlan, it.Ref, "Some monitors check more often than your plan allows.",
				fmt.Sprintf("Check them every %s", seconds(least)))
		})
	}
	it.Monitor.Input.CheckIntervalSeconds = &interval
	from, changes := m.regions(c.Locations)
	it.Monitor.Input.Regions = from
	it.Changes = append(it.Changes, changes...)
	return it
}

// limits sets the timeout from Checkly's maximum response time and the slow-response alert from its degraded one. base has set the interval.
func limits(c Check, it *imports.Item) {
	in := &it.Monitor.Input
	timeout := monitors.DefaultTimeout(*in.CheckIntervalSeconds)
	if c.MaxResponseTime > 0 {
		timeout = (c.MaxResponseTime + 999) / 1000
		if limit := min(monitors.MaxTimeoutSeconds, *in.CheckIntervalSeconds/2); timeout > limit {
			timeout = limit
			it.Changes = append(it.Changes, imports.Change{Reason: imports.ReasonTimeoutCapped,
				Text: fmt.Sprintf("Waits %d seconds for an answer, HawkEye's longest for this interval.", timeout)})
		} else if c.MaxResponseTime%1000 != 0 {
			it.Changes = append(it.Changes, imports.Change{
				Text: fmt.Sprintf("Waits %s for an answer: HawkEye's limit is in whole seconds.", plural(timeout, "second"))})
		}
		in.TimeoutSeconds = &timeout
	}
	switch slow := c.DegradedTime; {
	case slow <= 0:
	case in.Type == monitors.TypeDNS:
		it.Changes = append(it.Changes, imports.Change{Text: "Its degraded limit doesn't move: HawkEye has no slow-response alerts for DNS."})
	case slow >= timeout*1000:
		it.Changes = append(it.Changes, imports.Change{
			Text: fmt.Sprintf("Its degraded limit doesn't move: a slow-response alert must be below the timeout (%s).", plural(timeout, "second"))})
	case slow < monitors.MinSlowThresholdMs:
		it.Changes = append(it.Changes, imports.Change{
			Text: fmt.Sprintf("Its degraded limit doesn't move: HawkEye's slow-response alerts start at %d milliseconds.", monitors.MinSlowThresholdMs)})
	default:
		in.SlowThresholdMs = &slow
	}
}

// allDropped asks about a check that had assertions and keeps none of them.
func (m *mapper) allDropped(r string, had, kept int, ask *[]func()) {
	if had == 0 || kept > 0 {
		return
	}
	*ask = append(*ask, func() {
		m.p.Ask(imports.ReasonAssertionsAllDropped, r,
			"None of these checks' assertions exist in HawkEye, so they would only check that the address answers.", "Move them anyway")
	})
}

// siteInstead offers a website check of the host, and says what the original checked that a website check doesn't. Its response time limits
// aren't for a page, so they don't move.
func (m *mapper) siteInstead(c Check, host string, port int, reason imports.Reason, question string) {
	address := "https://" + strings.TrimSpace(host)
	if port == 80 {
		address = "http://" + strings.TrimSpace(host)
	}
	if _, why := monitors.NormalizeURL(address); why != "" {
		m.cantReach(c, "Its address "+why+".")
		return
	}
	var ask []func()
	it := m.base(c, false, &ask)
	it.Monitor.Input.URL = address
	if cfg := c.Request.SSLConfig; c.Type == "SSL" && cfg != nil {
		if cfg.SecurityBaseline != nil && cfg.SecurityBaseline.Enabled {
			it.Changes = append(it.Changes, imports.Change{
				Text: "Its rules on TLS version, key size and ciphers don't move: HawkEye checks that the certificate is valid and when it expires."})
		}
		if cfg.SkipChainValidation {
			m.sslNoted = append(m.sslNoted, it.Ref)
		}
	}
	if c.MaxResponseTime > 0 || c.DegradedTime > 0 {
		it.Changes = append(it.Changes, imports.Change{Text: "Its response time limits don't move: they aren't meant for a whole page."})
	}
	it.Changes = append(it.Changes, sentData(c)...)
	it.Changes = append(it.Changes, ipv6(c)...)
	it.Changes = append(it.Changes, dropAll(c.Request.Assertions)...)
	ask = append(ask, func() { m.p.Ask(reason, it.Ref, question, "Check the website instead") })
	m.allDropped(it.Ref, len(c.Request.Assertions), 0, &ask)
	m.finish(it, ask)
}

func (m *mapper) ssl(c Check) {
	cfg := c.Request.SSLConfig
	if cfg.Port != 443 && cfg.Port != 0 {
		m.cantMove(c, imports.ReasonSSLCheck, fmt.Sprintf("HawkEye checks certificates on port 443 only, not %d.", cfg.Port))
		return
	}
	m.siteInstead(c, cfg.Hostname, 443, imports.ReasonSSLCheck,
		"HawkEye watches certificates as part of a website check, and warns 30, 14, 7 and 1 days before one expires.")
}

// tcp maps a port check to a TCP monitor, or offers a website check for the web ports.
func (m *mapper) tcp(c Check) {
	port := c.Request.Port
	switch {
	case port == 80 || port == 443:
		m.siteInstead(c, c.Request.Hostname, port, imports.ReasonPortNotSupported,
			"Some monitors watch a web port. HawkEye checks those as websites, which also confirms the server answers.")
		return
	case !checks.IsTCPPort(port):
		m.cantMove(c, imports.ReasonPortNotSupported, fmt.Sprintf("HawkEye doesn't check port %d.", port))
		return
	case !m.t.Plan.TCPEnabled:
		// Create refuses TCP monitors on plans without them, so there is nothing to prepare.
		m.cantMove(c, imports.ReasonPortNeedsPlan, "Port checks come with a paid plan; move it after you upgrade.")
		return
	}
	host, _, why := monitors.ParseTCPHost(c.Request.Hostname)
	if why != "" {
		m.cantReach(c, "Its address can't be checked: "+why+".")
		return
	}
	var ask []func()
	it := m.base(c, false, &ask)
	in := &it.Monitor.Input
	in.Type, in.URL, in.TCPPort = monitors.TypeTCP, host, &port
	limits(c, &it)
	it.Changes = append(it.Changes, sentData(c)...)
	it.Changes = append(it.Changes, ipv6(c)...)
	it.Changes = append(it.Changes, dropAll(c.Request.Assertions)...)
	m.allDropped(it.Ref, len(c.Request.Assertions), 0, &ask)
	m.finish(it, ask)
}

func (m *mapper) dns(c Check) {
	record := strings.ToUpper(strings.TrimSpace(c.Request.RecordType))
	if !slices.Contains(checks.RecordTypes, record) {
		m.cantMove(c, imports.ReasonDNSRecordType, fmt.Sprintf("HawkEye doesn't check %s records.", record))
		return
	}
	host, err := publichost.ParseDNSName(c.Request.Query)
	if err != nil {
		m.cantReach(c, "It doesn't look up a public host name.")
		return
	}
	expected, kept := "", 0
	var changes []imports.Change
	for _, a := range c.Request.Assertions {
		if a.Source == "RESPONSE_CODE" && a.Comparison == "EQUALS" && a.Target != "NOERROR" {
			m.cantMove(c, imports.ReasonShouldFail, "It expects the lookup to fail; HawkEye's DNS checks expect an answer.")
			return
		}
		v := dnsAnswer(record, a)
		switch {
		case a.Source == "RESPONSE_CODE" && a.Comparison == "EQUALS": // HawkEye needs an answer, so it checks this already
			kept++
		case v != "" && (expected == "" || v == expected):
			expected = v
			kept++
		case v != "":
			changes = append(changes, dropped("A text answer assertion doesn't move: HawkEye checks one expected answer."))
		default:
			changes = append(changes, drop(a))
		}
	}
	var ask []func()
	it := m.base(c, false, &ask)
	in := &it.Monitor.Input
	in.Type, in.URL, in.DNSRecordType = monitors.TypeDNS, host, &record
	if expected != "" {
		in.DNSExpected = &expected
	}
	limits(c, &it)
	if c.Request.NameServer != "" {
		it.Changes = append(it.Changes, imports.Change{Text: "HawkEye asks its own DNS resolvers, not the name server you chose."})
	}
	it.Changes = append(it.Changes, changes...)
	m.allDropped(it.Ref, len(c.Request.Assertions), kept, &ask)
	m.finish(it, ask)
}

// dnsAnswer is the expected answer an assertion stands for, or "" when HawkEye has no exact match. Checkly looks for text anywhere in the
// answer. HawkEye does so for TXT, but compares whole addresses and host names: a full address is certainly one, a host name may be only the
// end of the one Checkly finds, and a monitor expecting it would always fail.
func dnsAnswer(record string, a Assertion) string {
	if a.Source != "TEXT_ANSWER" || a.Comparison != "CONTAINS" || a.Regex != "" || a.Property != "" {
		return ""
	}
	v := string(a.Target)
	switch record {
	case checks.RecordA, checks.RecordAAAA:
		if _, err := netip.ParseAddr(strings.TrimSpace(v)); err != nil {
			return ""
		}
	case checks.RecordTXT:
		if strings.Contains(v, `"`) { // Checkly's answer has the quotes around a record's text, HawkEye's doesn't
			return ""
		}
	default:
		return ""
	}
	norm, bad := checks.NormalizeDNSExpected(record, v)
	if bad != "" {
		return ""
	}
	return norm
}

// heartbeat moves a cron job check. It starts paused: the job pings Checkly until someone gives it HawkEye's address.
func (m *mapper) heartbeat(c Check) {
	h := c.Heartbeat
	it := m.draft(c)
	in := &it.Monitor.Input
	in.Type, in.Paused, it.Paused = monitors.TypeHeartbeat, true, true
	if expr := strings.TrimSpace(h.Expression); expr != "" {
		if !m.canSchedule(expr, h.Timezone) {
			m.cantMove(c, "", "HawkEye can't read its cron expression or time zone.")
			return
		}
		in.Schedule = &expr
		if h.Timezone != "" {
			in.Timezone = &h.Timezone
		}
	} else {
		every := h.Period * unitSeconds[h.PeriodUnit]
		if every <= 0 {
			m.cantMove(c, "", "Checkly didn't say how often it expects a ping.")
			return
		}
		if p := min(max(every, monitors.MinPeriodSeconds), monitors.MaxPeriodSeconds); p != every {
			every = p
			it.Changes = append(it.Changes, imports.Change{Text: fmt.Sprintf("Expects a ping every %s, the closest HawkEye allows.", seconds(p))})
		}
		in.CheckIntervalSeconds = &every
	}
	late := h.Grace * unitSeconds[h.GraceUnit]
	grace := min(max(late, monitors.MinGraceSeconds), monitors.MaxGraceSeconds)
	if grace != late {
		it.Changes = append(it.Changes, imports.Change{Text: fmt.Sprintf("Allows %s late, the closest HawkEye allows.", seconds(grace))})
	}
	in.GraceSeconds = &grace
	it.Changes = append(it.Changes, imports.Change{Text: "Your job needs HawkEye's ping address; the monitor starts paused until you change it."})
	m.finish(it, nil)
}

var unitSeconds = map[string]int{"seconds": 1, "minutes": 60, "hours": 3600, "days": 86400}

func (m *mapper) canSchedule(expr, zone string) bool {
	s, err := cronschedule.Parse(strings.Join(strings.Fields(expr), " "), zone)
	if err != nil {
		return false
	}
	now := m.t.Now
	if now.IsZero() {
		now = time.Now()
	}
	_, err = s.Check(now)
	return err == nil
}

// sentData notes a port check that sends something once connected.
func sentData(c Check) []imports.Change {
	if c.Type != "TCP" || c.Request.Data == "" {
		return nil
	}
	return []imports.Change{{Text: "HawkEye checks that the port accepts connections; it doesn't send the data."}}
}

// ipv6 notes a check that uses IPv6 only.
func ipv6(c Check) []imports.Change {
	if c.Request.IPFamily != "IPv6" {
		return nil
	}
	return []imports.Change{{Text: "HawkEye can't be told to use IPv6 only."}}
}

// tags are the import's own tag, the check's and its group's name.
func tags(c Check, g Group) []string {
	out := []string{ImportTag}
	for _, t := range append(slices.Clone(c.Tags), g.Name) {
		if t = strings.TrimSpace(t); t != "" && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

func name(c Check) string {
	if n := strings.TrimSpace(c.Name); n != "" {
		return n
	}
	return strings.TrimSpace("Checkly check " + c.ID)
}
