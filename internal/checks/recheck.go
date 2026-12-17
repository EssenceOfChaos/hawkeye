package checks

import "strings"

// Re-check settings of a monitor (monitors.recheck): when a healthy monitor fails, the same location checks it again shortly after instead of
// waiting a whole interval for the confirming check (docs/plan-immediate-recheck.md).
const (
	RecheckAuto   = "auto"   // re-check only when every request is read-only, so nothing that may change state is sent again unasked
	RecheckAlways = "always" // re-check whatever the request methods
	RecheckOff    = "off"    // never re-check
)

// WriteMethod reports whether an HTTP method may change state on the target (POST, PUT, PATCH, DELETE). GET, HEAD and OPTIONS are read-only.
func WriteMethod(method string) bool {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case "POST", "PUT", "PATCH", "DELETE":
		return true
	}
	return false
}
