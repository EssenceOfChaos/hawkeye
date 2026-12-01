package checks

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestEgressScriptPortsMatchAllowlist keeps the worker firewall (deploy/egress-filter.sh) and the TCP port allowlist in step: the network must
// allow exactly the web ports and the ports TCP monitors may check, so a bug in one layer is not a breach and a new port is never half added.
func TestEgressScriptPortsMatchAllowlist(t *testing.T) {
	got := egressScriptPorts(t, "TCP_PORTS")
	want := []int{80, 443}
	for _, p := range TCPPorts {
		want = append(want, p.Port)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("egress-filter.sh TCP_PORTS = %v, want 80, 443 and the TCP allowlist: %v", got, want)
	}
	for _, p := range NeverTCPPorts {
		if slices.Contains(got, p) {
			t.Fatalf("egress-filter.sh allows port %d, which must never be reachable", p)
		}
	}
}

// TestEgressScriptInfraPorts checks the ports HawkEye itself needs (WHOIS for domain expiry, SMTP submission for alert email) are let
// through, and that none of them is a port that must never be reachable.
func TestEgressScriptInfraPorts(t *testing.T) {
	got := egressScriptPorts(t, "INFRA_TCP_PORTS")
	for _, p := range []int{43, 465, 587, 2465, 2525, 2587} {
		if !slices.Contains(got, p) {
			t.Fatalf("egress-filter.sh INFRA_TCP_PORTS = %v, want it to include %d", got, p)
		}
	}
	for _, p := range NeverTCPPorts {
		if slices.Contains(got, p) {
			t.Fatalf("egress-filter.sh INFRA_TCP_PORTS allows port %d, which must never be reachable", p)
		}
	}
}

// egressScriptPorts reads the ports of a NAME="..." line in deploy/egress-filter.sh.
func egressScriptPorts(t *testing.T, name string) []int {
	t.Helper()
	script, err := os.ReadFile("../../deploy/egress-filter.sh")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^` + name + `="([0-9 ]+)"$`).FindSubmatch(script)
	if m == nil {
		t.Fatalf(`deploy/egress-filter.sh has no %s="..." line`, name)
	}
	var got []int
	for _, f := range strings.Fields(string(m[1])) {
		p, err := strconv.Atoi(f)
		if err != nil {
			t.Fatalf("%s entry %q is not a number", name, f)
		}
		got = append(got, p)
	}
	return got
}
