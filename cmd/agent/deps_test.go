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

// The BSD licenses of the code built into the agent require their notices to travel with every copy: each module the agent links must be in
// THIRD_PARTY_NOTICES.txt (embedded, printed by `hawkeye-agent licenses` and shipped with each release).
func TestTheNoticesCoverEveryModule(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{with .Module}}{{.Path}}{{end}}", ".").Output()
	if err != nil {
		t.Skipf("go list: %v", err)
	}
	if !strings.Contains(notices, "Copyright 2009 The Go Authors") {
		t.Error("the notices lack Go's own license")
	}
	for _, mod := range strings.Fields(string(out)) {
		if mod != "hawkeye" && !strings.Contains(notices, mod) {
			t.Errorf("the agent links %s, which is missing from THIRD_PARTY_NOTICES.txt", mod)
		}
	}
}
