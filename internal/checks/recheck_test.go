package checks

import "testing"

func TestWriteMethod(t *testing.T) {
	for m, want := range map[string]bool{"GET": false, "head": false, "OPTIONS": false, "POST": true, " put ": true, "patch": true, "DELETE": true} {
		if WriteMethod(m) != want {
			t.Errorf("WriteMethod(%q) = %v", m, !want)
		}
	}
}
