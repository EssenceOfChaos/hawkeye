package main

import (
	"os/exec"
	"strings"
	"testing"
)

// The agent runs on customers' machines, and their image scanners report every module it links. It must carry only what runs checks: no
// database, migration, error tracking or metrics code. A failure here usually means internal/checks or internal/checkspec started importing
// something from the server side; move that code to internal/results or internal/runcheck instead.
func TestTheAgentLinksNoServerCode(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Skipf("go list: %v", err)
	}
	allowed := map[string]bool{"github.com/google/uuid": true}
	for _, dep := range strings.Fields(string(out)) {
		first, _, _ := strings.Cut(dep, "/")
		switch {
		case !strings.Contains(first, "."): // the standard library and this module ("hawkeye/...")
			if strings.HasPrefix(dep, "hawkeye/") && (strings.Contains(dep, "results") || strings.Contains(dep, "runcheck") ||
				strings.Contains(dep, "database") || strings.Contains(dep, "metrics") || strings.Contains(dep, "errtrack")) {
				t.Errorf("the agent links %s", dep)
			}
		case !allowed[dep] && !strings.HasPrefix(dep, "vendor/"):
			t.Errorf("the agent links %s", dep)
		}
	}
}
