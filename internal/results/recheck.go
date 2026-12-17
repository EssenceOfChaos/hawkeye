package results

import (
	"time"

	"hawkeye/internal/checks"
)

// writeMethodsSQL is checks.WriteMethod's list for queries.
const writeMethodsSQL = `('POST', 'PUT', 'PATCH', 'DELETE')`

// recheckFacts is what deciding on a re-check needs to know about a result and its monitor.
type recheckFacts struct {
	setting          string        // checks.RecheckAuto, checks.RecheckAlways or checks.RecheckOff
	readOnly         bool          // every request the check sends is read-only (always true for DNS lookups)
	failed           bool          // the result is a failure
	fromRecheck      bool          // the result is itself a re-check
	counts           bool          // the result changes the monitor's health (not in maintenance, from a current location)
	locationFailures int           // the reporting location's failure streak, including this result
	locationDown     bool          // the reporting location is down
	monitorDown      bool          // the monitor is down (before this result)
	untilNextCheck   time.Duration // until the monitor's next scheduled check
}

// wantRecheck decides whether a result should be re-checked: a first failure of a healthy location on a healthy monitor, when the next
// scheduled check isn't about as soon as a re-check would be. That is at most one re-check per failure streak, and none while a monitor is
// down or recovering, so a site that is really down is checked at its normal rate.
func wantRecheck(f recheckFacts, failureThreshold int, delay time.Duration) bool {
	switch {
	case delay <= 0, failureThreshold < 2:
		return false // re-checks are off for this installation, or one failure already confirms an outage
	case f.setting == checks.RecheckOff, f.setting != checks.RecheckAlways && !f.readOnly:
		return false
	case !f.failed, f.fromRecheck, !f.counts:
		return false
	case f.locationFailures != 1, f.locationDown, f.monitorDown:
		return false
	}
	return f.untilNextCheck > 2*delay
}
