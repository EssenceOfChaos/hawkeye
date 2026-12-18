// Package agentversion holds the rule for which private location agents HawkEye still serves. It imports nothing of HawkEye, so the agent
// API, the private locations store and the alerts can all use it.
package agentversion

import "strings"

// Min is the oldest agent HawkEye still serves (docs/plan-private-locations.md, "Versions"). An older agent's claims are refused, its
// location shows "update needed", and the organization's owner gets one email (privatelocations.UpdateNoticeJob). Raise it only with a
// release that the agents it leaves behind can be updated to.
const Min = "1.0"

// TooOld reports whether an agent version is below Min: major.minor compared as numbers, and a missing or unreadable version is
// too old.
func TooOld(v string) bool {
	maj, min, ok := majorMinor(v)
	wantMaj, wantMin, _ := majorMinor(Min)
	return !ok || maj < wantMaj || maj == wantMaj && min < wantMin
}

func majorMinor(v string) (int, int, bool) {
	parts := strings.SplitN(strings.TrimPrefix(v, "v"), ".", 3)
	if len(parts) < 2 {
		return 0, 0, false
	}
	n := func(s string) (int, bool) {
		x := 0
		if s == "" || len(s) > 6 {
			return 0, false
		}
		for _, r := range s {
			if r < '0' || r > '9' {
				return 0, false
			}
			x = x*10 + int(r-'0')
		}
		return x, true
	}
	a, ok1 := n(parts[0])
	b, ok2 := n(parts[1])
	return a, b, ok1 && ok2
}
