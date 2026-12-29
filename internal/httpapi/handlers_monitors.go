package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"hawkeye/internal/audit"
	"hawkeye/internal/checks"
	"hawkeye/internal/cronschedule"
	"hawkeye/internal/monitors"
	"hawkeye/internal/organizations"
	"hawkeye/internal/plans"
	"hawkeye/internal/validation"
)

const orgKey = "organization_id"

// resolveOrg picks the organization a request acts on, verifies the caller belongs to it and that its two-factor rule doesn't shut them out. It
// runs on every signed-in request, so it reads all of that with one query (organizations.Service.Accesses).
func (h *handlers) resolveOrg(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if isToken, err := resolveToken(c); isToken {
			if err != nil {
				return err
			}
			return next(c)
		}
		var only *uuid.UUID
		if raw := c.Request().Header.Get("X-Organization-ID"); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				return mapError(organizations.ErrNotFound)
			}
			only = &id
		}
		list, err := h.orgs.Accesses(c.Request().Context(), currentUser(c).ID, only)
		if err != nil {
			return err
		}
		if len(list) == 0 {
			return mapError(organizations.ErrNotFound)
		}
		// Without a header the default is the organization the person owns (their own), not simply the oldest one: someone invited to an older team
		// would otherwise land in it instead of in their own account.
		chosen := list[0]
		for _, a := range list {
			if a.Role == organizations.RoleOwner {
				chosen = a
				break
			}
		}
		if h.twoFactor != nil && h.twoFactor.Evaluate(chosen.TwoFactorSince, &chosen.JoinedAt, chosen.TOTPEnabledAt).Blocked {
			return errTwoFactorRequired
		}
		c.Set(orgKey, chosen.ID)
		c.Set(roleKey, chosen.Role)
		return next(c)
	}
}

func currentOrg(c *echo.Context) uuid.UUID { return c.Get(orgKey).(uuid.UUID) }

func monitorID(c *echo.Context) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Param("monitorID"))
	if err != nil {
		return uuid.Nil, mapError(monitors.ErrNotFound)
	}
	return id, nil
}

// limitAPIError renders a plan limit with enough detail for the UI to explain and offer an upgrade.
func limitAPIError(e *plans.LimitError) *APIError {
	d := map[string]any{
		"limit_type":  e.Kind,
		"limit":       e.Limit,
		"used":        e.Used,
		"plan":        e.Plan.Code,
		"upgrade_url": e.UpgradeURL,
	}
	if e.Next != nil {
		d["next_plan"] = e.Next
	}
	return &APIError{Status: http.StatusForbidden, Code: "PLAN_LIMIT_REACHED", Message: e.Message(), Details: d}
}

func (h *handlers) listPlans(c *echo.Context) error {
	list, err := plans.List(c.Request().Context(), h.pool)
	if err != nil {
		return err
	}
	// Plans advertise their own location limit, even above the locations running today (more are added as customers need them);
	// monitors still use only the locations that exist (GET /regions). A single-location installation offers no multi-location checks.
	if len(h.regions.List()) <= 1 {
		for i := range list {
			list[i].MaxRegions = 1
		}
	}
	return c.JSON(http.StatusOK, map[string]any{"plans": list, "billing_enabled": h.billing != nil && h.billing.Enabled(),
		"annual_billing_enabled": h.billing != nil && h.billing.AnnualEnabled()})
}

func (h *handlers) usage(c *echo.Context) error {
	u, err := h.plans.Usage(c.Request().Context(), h.pool, currentOrg(c))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"usage": u})
}

func (h *handlers) listMonitors(c *echo.Context) error {
	f := monitors.ListFilter{Limit: 25, Query: c.QueryParam("q"), Status: c.QueryParam("status")}
	bad := map[string]string{}
	switch f.Status {
	case "", "unknown", "up", "down":
	default:
		bad["status"] = "must be unknown, up or down"
	}
	switch c.QueryParam("sort") {
	case "":
	case "problems":
		f.ProblemsFirst = true
	default:
		bad["sort"] = "must be problems, or left out for newest first"
	}
	if v := c.QueryParam("enabled"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			bad["enabled"] = "must be true or false"
		}
		f.Enabled = &b
	}
	if v := c.QueryParam("tag"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			bad["tag"] = "must be a tag id"
		}
		f.TagID = &id
	}
	if v := c.QueryParam("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			bad["limit"] = "must be between 1 and 100"
		}
		f.Limit = n
	}
	if v := c.QueryParam("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			bad["offset"] = "must be 0 or greater"
		}
		f.Offset = n
	}
	if len(bad) > 0 {
		return mapError(&validation.Error{Fields: bad})
	}
	list, total, err := h.monitors.List(c.Request().Context(), currentOrg(c), f)
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, map[string]any{"monitors": list, "total": total, "limit": f.Limit, "offset": f.Offset})
}

func (h *handlers) createMonitor(c *echo.Context) error {
	var in monitors.CreateInput
	if err := bind(c, &in); err != nil {
		return err
	}
	if err := requireVerifiedForWriteMethod(c, monitors.RequestWrites(in.Method, in.GraphQL) || monitors.StepsWrite(in.Steps)); err != nil {
		return err
	}
	if err := requireVerifiedForTCP(c, in.Type); err != nil {
		return err
	}
	m, err := h.monitors.Create(c.Request().Context(), currentOrg(c), in)
	if err != nil {
		return mapError(err)
	}
	details := map[string]any{"type": m.Type}
	if m.CaptureFailureBody {
		details["capture_failure_body"] = true // keeping response text is worth seeing in the log from the start
	}
	h.recordOrg(c, audit.MonitorCreated, monitorTarget(m), details)
	return c.JSON(http.StatusCreated, map[string]any{"monitor": m})
}

// requireVerifiedForWriteMethod keeps state-changing request methods (POST, PUT, PATCH, DELETE) behind a verified email address: a monitor
// repeats the request on every check, so an anonymous throwaway account must not be able to aim it at someone else's API.
// A GraphQL query only reads, so it needs no verified address; a mutation does.
func requireVerifiedForWriteMethod(c *echo.Context, writes bool) error {
	if !writes || currentUser(c).EmailVerified() {
		return nil
	}
	return &APIError{Status: http.StatusForbidden, Code: "EMAIL_NOT_VERIFIED",
		Message: "Verify your email address to monitor with POST, PUT, PATCH or DELETE requests."}
}

// requireVerifiedForTCP keeps TCP port monitors behind a verified email address, for the same reason: a monitor connects to the host on every check.
func requireVerifiedForTCP(c *echo.Context, monitorType string) error {
	if strings.TrimSpace(monitorType) != monitors.TypeTCP || currentUser(c).EmailVerified() {
		return nil
	}
	return &APIError{Status: http.StatusForbidden, Code: "EMAIL_NOT_VERIFIED", Message: "Verify your email address to create TCP port monitors."}
}

// listTCPPorts returns the ports a TCP monitor may use, in the order the form shows them. It is the same on every plan.
func (h *handlers) listTCPPorts(c *echo.Context) error {
	return c.JSON(http.StatusOK, map[string]any{"ports": checks.TCPPorts})
}

func (h *handlers) getMonitor(c *echo.Context) error {
	id, err := monitorID(c)
	if err != nil {
		return err
	}
	m, err := h.monitors.Get(c.Request().Context(), currentOrg(c), id)
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, map[string]any{"monitor": m})
}

func (h *handlers) updateMonitor(c *echo.Context) error {
	id, err := monitorID(c)
	if err != nil {
		return err
	}
	var in monitors.UpdateInput
	fields, err := bindFields(c, &in)
	if err != nil {
		return err
	}
	// Only an unverified caller pays for reading the monitor: whether the change makes it a TCP monitor or a write depends on what is stored
	// (a plain body sent to a GraphQL query monitor turns its POST into a text request).
	if !currentUser(c).EmailVerified() {
		cur, err := h.monitors.Get(c.Request().Context(), currentOrg(c), id)
		if err != nil {
			return mapError(err)
		}
		if err := requireVerifiedForTCP(c, cur.Type); err != nil {
			return err
		}
		// Only a change into a write needs it: a monitor that already writes can still be renamed or edited.
		if cur.Type == monitors.TypeHTTP && !cur.Writes() {
			if err := requireVerifiedForWriteMethod(c, monitors.UpdateWrites(cur, in)); err != nil {
				return err
			}
		}
	}
	if in.Steps != nil {
		if err := requireVerifiedForWriteMethod(c, monitors.StepsWrite(*in.Steps)); err != nil {
			return err
		}
	}
	m, err := h.monitors.Update(c.Request().Context(), currentOrg(c), id, in)
	if err != nil {
		return mapError(err)
	}
	h.recordOrg(c, audit.MonitorChanged, monitorTarget(m), map[string]any{"fields": fields})
	return c.JSON(http.StatusOK, map[string]any{"monitor": m})
}

func (h *handlers) deleteMonitor(c *echo.Context) error {
	id, err := monitorID(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	// Read first so the log can name what was deleted.
	m, err := h.monitors.Get(ctx, currentOrg(c), id)
	if err != nil {
		return mapError(err)
	}
	if err := h.monitors.Delete(ctx, currentOrg(c), id); err != nil {
		return mapError(err)
	}
	h.recordOrg(c, audit.MonitorDeleted, monitorTarget(m), nil)
	return c.NoContent(http.StatusNoContent)
}

func (h *handlers) setEnabled(c *echo.Context, enabled bool) error {
	id, err := monitorID(c)
	if err != nil {
		return err
	}
	m, err := h.monitors.SetEnabled(c.Request().Context(), currentOrg(c), id, enabled)
	if err != nil {
		return mapError(err)
	}
	action := audit.MonitorPaused
	if enabled {
		action = audit.MonitorResumed
	}
	h.recordOrg(c, action, monitorTarget(m), nil)
	return c.JSON(http.StatusOK, map[string]any{"monitor": m})
}

func monitorTarget(m monitors.Monitor) target { return target{"monitor", m.ID.String(), m.Name} }

func (h *handlers) pauseMonitor(c *echo.Context) error  { return h.setEnabled(c, false) }
func (h *handlers) resumeMonitor(c *echo.Context) error { return h.setEnabled(c, true) }

// previewHeartbeatSchedule checks a cron schedule and time zone the way saving a heartbeat does, and lists the next runs, so the form shows what an
// expression means before it is saved.
func (h *handlers) previewHeartbeatSchedule(c *echo.Context) error {
	var in struct {
		Schedule string `json:"schedule"`
		Timezone string `json:"timezone"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	tz := strings.TrimSpace(in.Timezone)
	loc, err := cronschedule.Location(tz)
	if err != nil {
		return mapError(validation.New("timezone", err.Error()))
	}
	sched, err := cronschedule.Parse(in.Schedule, tz)
	if err != nil {
		return mapError(validation.New("schedule", err.Error()))
	}
	now := time.Now()
	gap, err := sched.Check(now)
	if err != nil {
		return mapError(validation.New("schedule", err.Error()))
	}
	runs := []string{}
	for _, r := range sched.NextRuns(now, 5) {
		runs = append(runs, r.In(loc).Format(time.RFC3339))
	}
	return c.JSON(http.StatusOK, map[string]any{"next_runs": runs, "shortest_gap_seconds": int(gap / time.Second), "timezone": loc.String()})
}
