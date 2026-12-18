package privatelocations

import "testing"

func TestOlderThan(t *testing.T) {
	for _, c := range []struct {
		version, fixed string
		want           bool
	}{
		{"1.0.2", "1.0.3", true},
		{"1.0.3", "1.0.3", false},
		{"v1.0.4", "1.0.3", false},
		{"1.1", "1.0.3", false},
		{"1.0", "1.0.3", true},
		{"0.9.9", "1.0", true},
		{"1.0.3-rc1", "1.0.3", false},
		{"2.0.0", "1.10", false},
		{"1.9", "1.10", true},
		{"", "1.0.3", true},    // never connected: may run the vulnerable version
		{"dev", "1.0.3", true}, // unreadable
	} {
		if got := olderThan(c.version, c.fixed); got != c.want {
			t.Errorf("olderThan(%q, %q) = %v, want %v", c.version, c.fixed, got, c.want)
		}
	}
}
