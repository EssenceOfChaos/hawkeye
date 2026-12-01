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
	script, err := os.ReadFile("../../deploy/egress-filter.sh")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^TCP_PORTS="([0-9 ]+)"$`).FindSubmatch(script)
	if m == nil {
		t.Fatal(`deploy/egress-filter.sh has no TCP_PORTS="..." line`)
	}
	var got []int
	for _, f := range strings.Fields(string(m[1])) {
		p, err := strconv.Atoi(f)
		if err != nil {
			t.Fatalf("TCP_PORTS entry %q is not a number", f)
		}
		got = append(got, p)
	}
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
