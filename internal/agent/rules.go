package agent

import (
	"fmt"
	"net/netip"
	"strings"

	"hawkeye/internal/safehttp"
)

// alwaysDenied are addresses no check from an agent may reach, whatever the customer's lists say: the cloud metadata services (which hand out
// the host's credentials) and addresses that are never a real destination. HawkEye's server can't change this: it is enforced on the agent.
var alwaysDenied = []netip.Prefix{
	netip.MustParsePrefix("169.254.0.0/16"),         // link-local, including 169.254.169.254 (AWS, GCP, Azure, Oracle and others)
	netip.MustParsePrefix("100.100.100.200/32"),     // Alibaba Cloud metadata
	netip.MustParsePrefix("fd00:ec2::254/128"),      // AWS metadata over IPv6
	netip.MustParsePrefix("fe80::/10"),              // IPv6 link-local
	netip.MustParsePrefix("0.0.0.0/8"),              // "this network"
	netip.MustParsePrefix("224.0.0.0/4"),            // multicast
	netip.MustParsePrefix("240.0.0.0/4"),            // reserved, including broadcast
	netip.MustParsePrefix("::/128"),                 // unspecified
	netip.MustParsePrefix("ff00::/8"),               // IPv6 multicast
	netip.MustParsePrefix("64:ff9b::a9fe:0/112"),    // NAT64 forms of 169.254.0.0/16
	netip.MustParsePrefix("64:ff9b::6464:64c8/128"), // NAT64 form of 100.100.100.200
}

var loopback = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")}

// Rules decide which destinations the agent's checks may reach (docs/plan-private-locations.md, "Network rules on the agent"):
//
//   - the always-denied addresses never;
//   - anything on the deny list never;
//   - loopback only when the allow list names it (an address or network that covers it, or the host name, such as "localhost");
//   - with an allow list, only what it names; without one, everything else.
//
// A list entry is an address ("10.1.2.3"), a network ("10.0.0.0/8"), a host name ("intranet.example.com") or a wildcard for the names under
// a domain ("*.corp.example.com", which doesn't match corp.example.com itself). A host name entry matches the name a check asked for, so
// "intranet.example.com" allows whatever addresses that name resolves to, except the always-denied ones and the deny list.
type Rules struct {
	allowNets, denyNets   []netip.Prefix
	allowNames, denyNames []string
}

// ParseRules reads the allow and deny lists: entries separated by commas or white space.
func ParseRules(allow, deny string) (Rules, error) {
	var r Rules
	var err error
	if r.allowNets, r.allowNames, err = parseList("HAWKEYE_AGENT_ALLOW", allow); err != nil {
		return Rules{}, err
	}
	if r.denyNets, r.denyNames, err = parseList("HAWKEYE_AGENT_DENY", deny); err != nil {
		return Rules{}, err
	}
	return r, nil
}

func parseList(setting, list string) ([]netip.Prefix, []string, error) {
	var nets []netip.Prefix
	var names []string
	for _, e := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' }) {
		if p, err := netip.ParsePrefix(e); err == nil {
			nets = append(nets, p.Masked())
			continue
		}
		if a, err := netip.ParseAddr(e); err == nil {
			nets = append(nets, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
			continue
		}
		name := normalizeName(e)
		label := strings.TrimPrefix(name, "*.")
		if name == "" || strings.Contains(label, "*") || strings.ContainsAny(name, "/:@ ") || strings.Contains(e, "/") {
			return nil, nil, fmt.Errorf("%s: %q is not an address, a network (10.0.0.0/8), a host name or *.domain", setting, e)
		}
		names = append(names, name)
	}
	return nets, names, nil
}

func normalizeName(s string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".")
}

// Restricted reports whether an allow list is set (the docs recommend one).
func (r Rules) Restricted() bool { return len(r.allowNets) > 0 || len(r.allowNames) > 0 }

// AllowIP is the part of the rules that needs no host name. It is checked on the socket itself as a second guard.
func (r Rules) AllowIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || in(alwaysDenied, ip) || in(r.denyNets, ip) {
		return false
	}
	// Loopback needs an allow entry; which one is decided with the host name (Permit). Without any entry that could allow it, refuse it here.
	return !in(loopback, ip) || len(r.allowNames) > 0 || in(r.allowNets, ip)
}

// Permit is the whole decision for a host name (or an address given directly) and one address it resolved to.
func (r Rules) Permit(host string, ip netip.Addr) bool {
	ip = ip.Unmap()
	host = normalizeName(host)
	if !r.AllowIP(ip) || matches(r.denyNames, host) {
		return false
	}
	listed := in(r.allowNets, ip) || matches(r.allowNames, host)
	if in(loopback, ip) || r.Restricted() {
		return listed
	}
	return true
}

// SafeHTTP is the agent's destination policy for internal/checks: the rules above, with private addresses allowed (they are the point) and
// any port.
func (r Rules) SafeHTTP() safehttp.Config {
	return safehttp.Config{
		AllowIP:   r.AllowIP,
		Permit:    r.Permit,
		AllowPort: func(p int) bool { return p >= 1 && p <= 65535 },
	}
}

func in(nets []netip.Prefix, ip netip.Addr) bool {
	for _, p := range nets {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

func matches(names []string, host string) bool {
	if host == "" {
		return false
	}
	for _, n := range names {
		if domain, ok := strings.CutPrefix(n, "*."); ok {
			if strings.HasSuffix(host, "."+domain) {
				return true
			}
		} else if host == n {
			return true
		}
	}
	return false
}
