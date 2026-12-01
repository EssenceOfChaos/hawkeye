package checks

import (
	"slices"
	"testing"

	"hawkeye/internal/safehttp"
)

func TestTCPPortsExactList(t *testing.T) {
	want := []int{21, 22, 110, 143, 465, 587, 990, 993, 995, 1433, 1883, 2083, 2087, 2096, 3000, 3306, 3389, 4200, 5000, 5432, 5672,
		6379, 6443, 8000, 8080, 8081, 8443, 8883, 9200, 25565, 27015, 27017}
	var got []int
	seen := map[int]bool{}
	for _, p := range TCPPorts {
		if seen[p.Port] {
			t.Errorf("port %d is listed twice", p.Port)
		}
		seen[p.Port] = true
		if p.Label == "" || p.Group == "" {
			t.Errorf("port %d needs a label and a group, got %q and %q", p.Port, p.Label, p.Group)
		}
		got = append(got, p.Port)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("allowlist = %v, want %v", got, want)
	}
	if len(TCPPorts) != 32 {
		t.Fatalf("len(TCPPorts) = %d, want 32", len(TCPPorts))
	}
	for _, port := range want {
		if !IsTCPPort(port) {
			t.Errorf("IsTCPPort(%d) = false, want true", port)
		}
	}
}

func TestTCPPortsNeverIncludesBlocked(t *testing.T) {
	for _, port := range NeverTCPPorts {
		if IsTCPPort(port) {
			t.Errorf("IsTCPPort(%d) = true, want false", port)
		}
	}
}

func TestTCPPortsOnlyRDPWarns(t *testing.T) {
	for _, p := range TCPPorts {
		if p.Port == 3389 {
			if p.Warning != RDPWarning || p.Warning == "" {
				t.Errorf("3389 warning = %q, want RDPWarning", p.Warning)
			}
			continue
		}
		if p.Warning != "" {
			t.Errorf("port %d has warning %q, want none", p.Port, p.Warning)
		}
	}
}

func TestWebPortsStayWebOnly(t *testing.T) {
	if safehttp.IsAllowedPort(5432) {
		t.Error("safehttp.IsAllowedPort(5432) = true, want false")
	}
	if !safehttp.IsAllowedPort(443) {
		t.Error("safehttp.IsAllowedPort(443) = false, want true")
	}
}
