package imports

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCopyNamesPagesAsTheMenuDoes keeps what an import tells people in step with the app's menu: the page at /notifications is "Alerts".
func TestCopyNamesPagesAsTheMenuDoes(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	more, _ := filepath.Glob("uptimerobot/*.go")
	for _, f := range append(files, more...) {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "//") {
				continue
			}
			if strings.Contains(line, "Notifications page") {
				t.Errorf("%s:%d says \"Notifications page\"; the menu calls it the Alerts page", f, i+1)
			}
		}
	}
}
