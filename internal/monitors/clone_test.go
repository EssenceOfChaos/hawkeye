package monitors

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCloneName(t *testing.T) {
	if got := cloneName("API"); got != "API (copy)" {
		t.Fatalf("short name: %q", got)
	}
	long := strings.Repeat("a", 100)
	if got := cloneName(long); utf8.RuneCountInString(got) != 100 || !strings.HasSuffix(got, " (copy)") {
		t.Fatalf("a 100-character name: %q (%d)", got, utf8.RuneCountInString(got))
	}
	accented := strings.Repeat("é", 99)
	got := cloneName(accented)
	if !utf8.ValidString(got) || utf8.RuneCountInString(got) > 100 || !strings.HasSuffix(got, " (copy)") {
		t.Fatalf("multi-byte name: %q (%d runes, valid %v)", got, utf8.RuneCountInString(got), utf8.ValidString(got))
	}
}
