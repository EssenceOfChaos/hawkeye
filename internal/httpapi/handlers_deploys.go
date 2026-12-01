package httpapi

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"hawkeye/internal/audit"
	"hawkeye/internal/deploys"
)

// Deploys (internal/deploys, docs/plan-deploy-maintenance.md): a customer's CI pipeline quiets alerts while it deploys and asks for a check
// afterwards. Open to deploy keys (which can do nothing else), the owner's own write keys and the owner's session.

// deployOutcome is the body of a finish or a check: 200 when every checked monitor passed, 422 otherwise, so `curl --fail-with-body` fails the
// pipeline and prints which monitor failed. TCP monitors are listed in scheduled_only (always a list) and never fail it.
func deployOutcome(c *echo.Context, d *deploys.Deploy, out deploys.Outcome, verified bool) error {
	checks, passed := out.Checks, out.Passed
	scheduledOnly := out.ScheduledOnly
	if scheduledOnly == nil {
		scheduledOnly = []deploys.ScheduledOnly{}
	}
	// A struct, not a map, so the sentence a person reads in a CI log comes first.
	body := struct {
		Message       string                  `json:"message"`
		Passed        bool                    `json:"passed"`
		Checks        []deploys.Check         `json:"checks"`
		ScheduledOnly []deploys.ScheduledOnly `json:"scheduled_only"` // TCP monitors: checked on schedule only
		Deploy        *deploys.Deploy         `json:"deploy,omitempty"`
	}{Passed: passed, Checks: checks, ScheduledOnly: scheduledOnly, Deploy: d}
	failed := 0
	for _, ch := range checks {
		if !ch.Passed {
			failed++
		}
	}
	// TCP monitors are not checked here; saying how many keeps "0 checked" from reading as if the deploy covered nothing.
	left := ""
	switch n := len(scheduledOnly); n {
	case 0:
	case 1:
		left = " 1 monitor left to its schedule."
	default:
		left = " " + strconv.Itoa(n) + " monitors left to their schedule."
	}
	switch {
	case !verified:
		body.Message = "Deploy finished: alerts are back on. No check was asked for."
	case passed:
		body.Message = "Every monitor passed its check (" + strconv.Itoa(len(checks)) + " checked)." + left
	default:
		msg := strconv.Itoa(failed) + " of " + strconv.Itoa(len(checks)) + " monitors failed their check:"
		for _, ch := range checks {
			if !ch.Passed && ch.Error != nil {
				msg += " " + ch.Name + " (" + *ch.Error + ");"
			}
		}
		body.Message = msg[:len(msg)-1] + "." + left
		return c.JSON(http.StatusUnprocessableEntity, body)
	}
	return c.JSON(http.StatusOK, body)
}

func failedCount(checks []deploys.Check) int {
	n := 0
	for _, ch := range checks {
		if !ch.Passed {
			n++
		}
	}
	return n
}

func (h *handlers) startDeploy(c *echo.Context) error {
	var in deploys.StartInput
	if err := bind(c, &in); err != nil {
		return err
	}
	d, extended, err := h.deploys.Start(c.Request().Context(), currentOrg(c), principalTokenID(c), in)
	if err != nil {
		return mapError(err)
	}
	details := map[string]any{"minutes": in.Minutes, "monitors": d.Monitors, "extended": extended}
	if d.Tag != nil {
		details["tag"] = *d.Tag
	}
	if d.Note != nil {
		details["note"] = *d.Note
	}
	if in.Minutes == 0 {
		details["minutes"] = deploys.DefaultMinutes
	}
	h.recordOrg(c, audit.DeployStarted, target{"deploy", d.ID.String(), deployName(d)}, details)
	status := http.StatusCreated
	if extended {
		status = http.StatusOK
	}
	return c.JSON(status, map[string]any{"deploy": d, "extended": extended})
}

func (h *handlers) finishDeploy(c *echo.Context) error {
	verify := c.QueryParam("verify") != "false"
	d, out, err := h.deploys.Finish(c.Request().Context(), currentOrg(c), principalTokenID(c), c.Param("deployID"), verify)
	if err != nil {
		return mapError(err)
	}
	details := map[string]any{}
	if verify {
		details["verified"], details["failed"] = out.Passed, failedCount(out.Checks)
	}
	h.recordOrg(c, audit.DeployFinished, target{"deploy", d.ID.String(), deployName(d)}, details)
	return deployOutcome(c, &d, out, verify)
}

func (h *handlers) checkDeploy(c *echo.Context) error {
	var in deploys.Target
	if err := bind(c, &in); err != nil {
		return err
	}
	out, err := h.deploys.CheckNow(c.Request().Context(), currentOrg(c), in)
	if err != nil {
		return mapError(err)
	}
	h.recordOrg(c, audit.DeployChecked, target{"deploy", "", ""}, map[string]any{"passed": out.Passed, "failed": failedCount(out.Checks)})
	return deployOutcome(c, nil, out, true)
}

func (h *handlers) listDeploys(c *echo.Context) error {
	list, err := h.deploys.List(c.Request().Context(), currentOrg(c), 20)
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, map[string]any{"deploys": list})
}

// deployName is how the security log names a deploy: its tag, or "every monitor".
func deployName(d deploys.Deploy) string {
	if d.Tag != nil {
		return *d.Tag
	}
	if d.AllMonitors {
		return "every monitor"
	}
	return strconv.Itoa(d.Monitors) + " monitors"
}
