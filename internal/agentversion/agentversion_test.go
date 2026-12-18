package agentversion

import "testing"

func TestTooOld(t *testing.T) {
	for v, want := range map[string]bool{
		"1.0": false, "1.0.0": false, "v1.0.3": false, "1.12.0": false, "2.0.0-rc1": false,
		"": true, "0.9.9": true, "1": true, "a.b": true, "1.x": true, "-1.0": true, "1234567.0": true,
	} {
		if got := TooOld(v); got != want {
			t.Errorf("TooOld(%q) = %v, want %v", v, got, want)
		}
	}
}
