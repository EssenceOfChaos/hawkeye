package agent

import (
	"net/netip"
	"strings"
	"testing"
)

func mustRules(t *testing.T, allow, deny string) Rules {
	t.Helper()
	r, err := ParseRules(allow, deny)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestMetadataIsAlwaysDenied(t *testing.T) {
	// Even an allow list that names them, or names the host, can't open the metadata services.
	for _, r := range []Rules{
		mustRules(t, "", ""),
		mustRules(t, "169.254.0.0/16, 0.0.0.0/0, ::/0, metadata.google.internal, 100.100.100.200", ""),
	} {
		for _, ip := range []string{"169.254.169.254", "169.254.170.2", "100.100.100.200", "fd00:ec2::254", "::ffff:169.254.169.254",
			"64:ff9b::a9fe:a9fe", "fe80::1", "0.0.0.0", "224.0.0.1", "255.255.255.255", "::"} {
			addr := netip.MustParseAddr(ip)
			if r.AllowIP(addr) || r.Permit("metadata.google.internal", addr) || r.Permit(ip, addr) {
				t.Errorf("%s was allowed (allow list set: %v)", ip, r.Restricted())
			}
		}
	}
}

func TestLoopbackNeedsToBeAllowed(t *testing.T) {
	lo, lo6 := netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("::1")
	none := mustRules(t, "", "")
	if none.AllowIP(lo) || none.Permit("localhost", lo) || none.Permit("::1", lo6) {
		t.Error("loopback allowed without an allow entry")
	}
	byAddr := mustRules(t, "127.0.0.1", "")
	if !byAddr.Permit("127.0.0.1", lo) || byAddr.Permit("::1", lo6) {
		t.Error("an allowed loopback address")
	}
	byName := mustRules(t, "localhost", "")
	if !byName.Permit("localhost", lo) || byName.Permit("evil.example", lo) {
		t.Error("loopback by host name: only that name may reach it")
	}
	// An allow list for other networks doesn't open loopback.
	other := mustRules(t, "10.0.0.0/8", "")
	if other.AllowIP(lo) || other.Permit("localhost", lo) {
		t.Error("loopback allowed by an unrelated allow list")
	}
	// Without an allow list, a name that resolves to loopback is still refused.
	if none.Permit("sneaky.example", lo) {
		t.Error("a name resolving to loopback was allowed")
	}
}

func TestWithoutAnAllowListEverythingElseIsAllowed(t *testing.T) {
	r := mustRules(t, "", "")
	for _, ip := range []string{"10.1.2.3", "192.168.0.10", "172.16.5.4", "100.64.0.7", "fd12:3456::1", "93.184.216.34"} {
		if !r.Permit("host.example", netip.MustParseAddr(ip)) {
			t.Errorf("%s refused", ip)
		}
	}
}

func TestTheAllowListIsEnforced(t *testing.T) {
	r := mustRules(t, "10.20.0.0/16, intranet.corp.example, *.svc.corp.example", "")
	cases := []struct {
		host, ip string
		want     bool
	}{
		{"10.20.3.4", "10.20.3.4", true},
		{"anything.example", "10.20.3.4", true}, // the address is listed, whatever the name
		{"10.21.0.1", "10.21.0.1", false},
		{"intranet.corp.example", "192.168.1.5", true},
		{"INTRANET.corp.example.", "192.168.1.5", true},
		{"other.corp.example", "192.168.1.5", false},
		{"api.svc.corp.example", "192.168.1.6", true},
		{"a.b.svc.corp.example", "192.168.1.6", true},
		{"svc.corp.example", "192.168.1.6", false}, // *.domain doesn't match the domain itself
		{"evilsvc.corp.example", "192.168.1.6", false},
		{"intranet.corp.example", "169.254.169.254", false},
		{"public.example", "93.184.216.34", false},
	}
	for _, c := range cases {
		if got := r.Permit(c.host, netip.MustParseAddr(c.ip)); got != c.want {
			t.Errorf("Permit(%s, %s) = %v, want %v", c.host, c.ip, got, c.want)
		}
	}
}

func TestTheDenyListWins(t *testing.T) {
	r := mustRules(t, "10.0.0.0/8, *.corp.example", "10.9.0.0/16, vault.corp.example")
	if r.Permit("10.9.1.1", netip.MustParseAddr("10.9.1.1")) || r.AllowIP(netip.MustParseAddr("10.9.1.1")) {
		t.Error("a denied network was allowed")
	}
	if r.Permit("vault.corp.example", netip.MustParseAddr("10.1.1.1")) {
		t.Error("a denied host was allowed")
	}
	if !r.Permit("wiki.corp.example", netip.MustParseAddr("10.1.1.1")) {
		t.Error("an allowed host was refused")
	}
	// A deny list alone leaves everything else open.
	d := mustRules(t, "", "192.168.0.0/16")
	if d.Permit("x", netip.MustParseAddr("192.168.4.4")) || !d.Permit("x", netip.MustParseAddr("10.4.4.4")) {
		t.Error("deny list alone")
	}
}

func TestBadListEntriesAreRefused(t *testing.T) {
	for _, bad := range []string{"10.0.0.0/33", "http://intranet", "a*.corp.example", "*.*.example", "user@host", "host:8080", "*."} {
		if _, err := ParseRules(bad, ""); err == nil || !strings.Contains(err.Error(), "HAWKEYE_AGENT_ALLOW") {
			t.Errorf("allow %q: %v", bad, err)
		}
		if _, err := ParseRules("", bad); err == nil || !strings.Contains(err.Error(), "HAWKEYE_AGENT_DENY") {
			t.Errorf("deny %q: %v", bad, err)
		}
	}
	r := mustRules(t, " 10.0.0.0/8,\n192.168.1.7  host.example ", "")
	if len(r.allowNets) != 2 || len(r.allowNames) != 1 {
		t.Fatalf("parsed %+v", r)
	}
}
