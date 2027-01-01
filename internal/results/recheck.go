package results

import (
	"time"

	"hawkeye/internal/checks"
)

// writesSQL is monitors.SendsWrite for queries, on a row of monitors or monitor_steps: checks.WriteMethod's list, except a GraphQL query.
const writesSQL = `(upper(method) IN ('POST', 'PUT', 'PATCH', 'DELETE') AND graphql_operation IS DISTINCT FROM 'query')`

// recheckFacts is what deciding on a re-check needs to know about a result and its monitor.
type recheckFacts struct {
	setting           string        // checks.RecheckAuto, checks.RecheckAlways or checks.RecheckOff
	readOnly          bool          // every request the check sends is read-only (always true for DNS lookups)
	failed            bool          // the result is a failure
	fromRecheck       bool          // the result is itself a re-check
	counts            bool          // the result changes the monitor's health (not in maintenance, from a current location)
	locationFailures  int           // the reporting location's failure streak, including this result
	locationSuccesses int           // the reporting location's success streak, including this result
	locationDown      bool          // the reporting location is down (after this result)
	monitorDown       bool          // the monitor is down (before this result)
	untilNextCheck    time.Duration // until the monitor's next scheduled check
}

// fastRecheckDelay is the shortest a monitor's re-check delay is cut to, whatever its interval: shorter would confirm blips of a few seconds
// as outages.
const fastRecheckDelay = 5 * time.Second

// recheckDelay is how long after a result its re-check runs, for a monitor checked every interval: the installation's delay, cut to a third
// of the interval when that is shorter (never below fastRecheckDelay, or the installation's delay if that is shorter still), so the re-check
// lands well before the next scheduled check: 10 s on a 30-second monitor, confirming an outage after 10 to 40 s rather than the 30 to 60 s
// two scheduled checks take, and 5 s on a 15-second one, confirming it after 5 to 20 s (and so alerting on shorter outages too:
// docs/plan-fifteen-second-checks.md, "Measured time to alert"). 0 (re-checks off) stays 0.
func recheckDelay(base, interval time.Duration) time.Duration {
	if third := interval / 3; third < base {
		return max(third, min(base, fastRecheckDelay))
	}
	return base
}

// wantRecheck decides whether a result should be re-checked from the same location shortly after, instead of waiting a whole interval for the
// next check to confirm it. Two results are:
//
//   - a first failure of a healthy location on a healthy monitor, to confirm an outage (or clear a blip) quickly;
//   - a first success of a down location on a down monitor, to confirm the recovery quickly, so an hourly monitor's incident doesn't stay open
//     an extra hour after the site is back.
//
// Either way, only when the next scheduled check isn't about as soon as a re-check would be. That is at most one re-check per streak: a site that
// stays down, or stays up, is checked at its normal rate.
func wantRecheck(f recheckFacts, th checks.Thresholds, delay time.Duration) bool {
	th = th.Normalized()
	switch {
	case delay <= 0, f.fromRecheck, !f.counts:
		return false // re-checks are off for this installation, the result already is one, or it changes nothing
	case f.setting == checks.RecheckOff, f.setting != checks.RecheckAlways && !f.readOnly:
		return false
	case f.untilNextCheck <= 2*delay:
		return false
	case f.failed:
		// th.Failure < 2: one failure already confirms an outage.
		return th.Failure >= 2 && f.locationFailures == 1 && !f.locationDown && !f.monitorDown
	default:
		// th.Recovery < 2: one success already confirms the recovery.
		return th.Recovery >= 2 && f.locationSuccesses == 1 && f.locationDown && f.monitorDown
	}
}
