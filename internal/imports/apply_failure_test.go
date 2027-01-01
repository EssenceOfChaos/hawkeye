package imports

import (
	"testing"

	"hawkeye/internal/plans"
)

// A monitor an import can't create says which limit stopped it: the number of monitors, or the checks they would make.
func TestAnImportSaysWhichLimitStoppedAMonitor(t *testing.T) {
	rate := &plans.LimitError{Kind: plans.LimitCheckRate, Limit: 100, Used: 104, Plan: plans.Plan{Name: "Big"}}
	if reason, text := monitorFailure(rate); reason == ReasonOverMonitorLimit || text != rate.Message() {
		t.Errorf("checks a minute: %q %q", reason, text)
	}
	if reason, text := monitorFailure(&plans.LimitError{Kind: plans.LimitMonitors}); reason != ReasonOverMonitorLimit || text != "Your plan's monitor limit is reached." {
		t.Errorf("monitors: %q %q", reason, text)
	}
}
