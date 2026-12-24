package monitors

import (
	"context"
	"errors"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hawkeye/internal/checks"
	"hawkeye/internal/publichost"
	"hawkeye/internal/safehttp"
)

// TCPCheck is what a TCP monitor connects to. PausedForPlan is set while the monitor isn't checked because the plan no longer includes TCP
// monitors; it resumes on upgrade.
type TCPCheck struct {
	Port          int    `json:"port"`
	Label         string `json:"label"`
	PausedForPlan bool   `json:"paused_for_plan"`
}

const (
	tcpIPv6Reason   = "IPv6 addresses aren't supported yet"
	tcpPortReason   = "must be one of the supported ports"
	tcpPort25Reason = "port 25 is blocked: checking mail servers from HawkEye's addresses risks them being listed as spam sources"
	tcpNotUsed      = "is not used by TCP monitors"
)

// tcpLabel names a port from the allowlist ("" for a port not on it).
func tcpLabel(port int) string {
	for _, p := range checks.TCPPorts {
		if p.Port == port {
			return p.Label
		}
	}
	return ""
}

// ParseTCPHost reads the host a TCP monitor connects to: a host name or a public IPv4 address, optionally with a port (db.example.com:5432),
// a tcp:// prefix or a pasted http(s) URL, which is reduced to its host. port is 0 when none was given; reason is a field error, "" when the
// host is accepted. Like NormalizeURL this is early feedback, not the SSRF control: every dialed address is checked at connect time.
func ParseTCPHost(raw string) (host string, port int, reason string) { return parseTCPHost(raw, false) }

// parseTCPHost is ParseTCPHost, with private's rules for a monitor on private locations (privateHost) instead of the public ones.
func parseTCPHost(raw string, private bool) (host string, port int, reason string) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxURLLen {
		return "", 0, "must be a host name or IPv4 address, such as db.example.com"
	}
	withScheme := raw
	if !strings.Contains(raw, "://") {
		withScheme = "tcp://" + raw
	}
	if strings.Contains(withScheme, "[") {
		return "", 0, tcpIPv6Reason
	}
	// A bare IPv6 address doesn't parse as a URL host; catch it before url.Parse gives a less helpful reason.
	rest := strings.TrimSuffix(withScheme[strings.Index(withScheme, "://")+3:], "/")
	if ip, err := netip.ParseAddr(rest); err == nil && ip.Is6() {
		return "", 0, tcpIPv6Reason
	}
	u, err := url.Parse(withScheme)
	if err != nil {
		return "", 0, "must be a host name or IPv4 address, such as db.example.com"
	}
	switch strings.ToLower(u.Scheme) {
	case "tcp", "http", "https":
	default:
		return "", 0, "must be a host name or IPv4 address, such as db.example.com"
	}
	if u.User != nil {
		return "", 0, "must not contain credentials"
	}
	if u.Opaque != "" || u.Host == "" {
		return "", 0, "must include a host name"
	}
	if u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return "", 0, "must be a host name only, without a path"
	}
	host = strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if strings.Contains(host, ":") {
		return "", 0, tcpIPv6Reason
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return "", 0, "the port must be between 1 and 65535"
		}
		port = n
	}
	if private {
		h, reason := privateHost(host, false)
		return h, port, reason
	}
	_, _, privateReason := parseTCPHost(raw, true)
	hint := ""
	if privateReason == "" {
		hint = privateHint
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if !safehttp.IsPublicIP(ip) {
			return "", 0, "must be a publicly reachable address" + hint
		}
		return ip.String(), port, ""
	}
	t, err := publichost.Parse(host)
	var invalid *publichost.InvalidHostError
	switch {
	case errors.As(err, &invalid):
		return "", 0, invalid.Reason + hint
	case err != nil:
		return "", 0, "must be a publicly reachable host" + hint
	}
	return t.Host, port, ""
}

// tcpRejected names the fields of a create request a TCP monitor doesn't use.
func tcpRejected(in CreateInput) map[string]string {
	bad := map[string]string{}
	set := map[string]bool{
		"method": in.Method != nil, "expected_status_code": in.ExpectedStatusCode != nil, "expected_status_codes": in.ExpectedStatusCodes != nil, "headers": in.Headers != nil, "body": in.Body != nil, "graphql": in.GraphQL != nil,
		"auth": in.Auth != nil, "assertions": in.Assertions != nil, "trace_context": in.TraceContext != nil, "trace_url": in.TraceURL != nil,
		"capture_failure_body": in.CaptureFailureBody != nil, "dns_record_type": in.DNSRecordType != nil, "dns_expected": in.DNSExpected != nil,
		"dns_change_alerts": in.DNSChangeAlerts != nil, "dns_change_strict": in.DNSChangeStrict != nil, "grace_seconds": in.GraceSeconds != nil,
		"steps": in.Steps != nil, "secrets": in.Secrets != nil, "cookies": in.Cookies != nil,
	}
	for field, sent := range set {
		if sent {
			bad[field] = tcpNotUsed
		}
	}
	return bad
}

// tcpUpdateRejected names the fields of an edit a TCP monitor doesn't use.
func tcpUpdateRejected(in UpdateInput) map[string]string {
	bad := map[string]string{}
	set := map[string]bool{
		"method": in.Method != nil, "expected_status_code": in.ExpectedStatusCode.Set, "expected_status_codes": in.ExpectedStatusCodes.Set, "headers": in.Headers != nil, "body": in.Body.Set, "graphql": in.GraphQL != nil,
		"auth": in.Auth != nil, "assertions": in.Assertions != nil, "trace_context": in.TraceContext != nil, "trace_url": in.TraceURL.Set,
		"capture_failure_body": in.CaptureFailureBody != nil, "dns_record_type": in.DNSRecordType != nil, "dns_expected": in.DNSExpected.Set,
		"dns_change_alerts": in.DNSChangeAlerts != nil, "dns_change_strict": in.DNSChangeStrict != nil, "grace_seconds": in.GraceSeconds != nil,
		"steps": in.Steps != nil, "secrets": in.Secrets != nil, "cookies": in.Cookies != nil,
	}
	for field, sent := range set {
		if sent {
			bad[field] = tcpNotUsed
		}
	}
	return bad
}

// tcpColumn is the stored form of the port: NULL unless a TCP monitor.
func (f *fields) tcpColumn() any {
	if f.kind != TypeTCP {
		return nil
	}
	return f.tcpPort
}

// validateTCP checks the host and port of a TCP monitor and the settings every checked monitor has. A TCP monitor only opens a connection, so the
// request fields were refused before this (tcpRejected) and are reset here.
func (f *fields) validateTCP(bad map[string]string) {
	host, hostPort, reason := parseTCPHost(f.url, f.isPrivate())
	if reason != "" {
		bad["url"] = reason
	} else {
		f.url = host
	}
	if hostPort != 0 {
		if f.tcpPortSet && f.tcpPort != hostPort {
			bad["tcp_port"] = "doesn't match the port in the host"
		} else {
			f.tcpPort = hostPort
		}
	}
	if _, taken := bad["tcp_port"]; !taken {
		switch {
		case f.tcpPort == 0 && !f.tcpPortSet:
			bad["tcp_port"] = "is required"
		case f.isPrivate(): // an agent may connect to any port inside its network (internal/agent)
			if f.tcpPort < 1 || f.tcpPort > 65535 {
				bad["tcp_port"] = "must be between 1 and 65535"
			}
		case f.tcpPort == 25:
			bad["tcp_port"] = tcpPort25Reason
		case !checks.IsTCPPort(f.tcpPort):
			bad["tcp_port"] = tcpPortReason
		}
	}
	f.validateTiming(bad)
	f.validateSlow(bad)
	f.method, f.expected, f.headers, f.body, f.assertions = "GET", nil, []checks.Header{}, nil, []checks.Assertion{}
	f.auth, f.keepSecret = checks.Auth{Type: checks.AuthNone}, false
}

// guardTCPResume refuses to turn a TCP monitor back on when the plan no longer includes TCP monitors. Other monitors pass.
func (s *Service) guardTCPResume(ctx context.Context, orgID, id uuid.UUID) error {
	var isTCP bool
	err := s.pool.QueryRow(ctx, `SELECT kind = 'tcp' FROM monitors WHERE id = $1 AND organization_id = $2 AND deleted_at IS NULL`, id, orgID).Scan(&isTCP)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil || !isTCP {
		return err
	}
	return s.plans.CanUseTCP(ctx, s.pool, orgID)
}
