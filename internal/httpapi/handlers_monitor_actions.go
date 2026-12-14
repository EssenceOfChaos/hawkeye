package httpapi

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"hawkeye/internal/audit"
)

// resetStats starts a monitor's stats fresh from now (POST /monitors/:monitorID/reset-stats).
func (h *handlers) resetStats(c *echo.Context) error { return h.statsSince(c, true) }

// restoreStats counts a monitor's earlier history again (DELETE /monitors/:monitorID/reset-stats).
func (h *handlers) restoreStats(c *echo.Context) error { return h.statsSince(c, false) }

func (h *handlers) statsSince(c *echo.Context, reset bool) error {
	id, err := monitorID(c)
	if err != nil {
		return err
	}
	set, action := h.monitors.RestoreStats, audit.MonitorStatsRestored
	if reset {
		set, action = h.monitors.ResetStats, audit.MonitorStatsReset
	}
	m, err := set(c.Request().Context(), currentOrg(c), id)
	if err != nil {
		return mapError(err)
	}
	h.recordOrg(c, action, monitorTarget(m), nil)
	h.forgetPublicPages()
	return c.JSON(http.StatusOK, map[string]any{"monitor": m})
}

// forgetPublicPages drops the cached status pages and client link pages, so a change to what they count shows on their next request.
func (h *handlers) forgetPublicPages() {
	if h.statusPages != nil {
		h.statusPages.Forget()
	}
	if h.clientLinks != nil {
		h.clientLinks.Forget()
	}
}

// cloneMonitor makes a paused copy of a monitor (POST /monitors/:monitorID/clone). The copy faces the same checks as creating it by hand: a
// verified address for repeated write requests and TCP monitors.
func (h *handlers) cloneMonitor(c *echo.Context) error {
	id, err := monitorID(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	src, err := h.monitors.Get(ctx, currentOrg(c), id)
	if err != nil {
		return mapError(err)
	}
	if err := requireVerifiedForWriteMethod(c, &src.Method); err != nil {
		return err
	}
	if err := requireVerifiedForTCP(c, src.Type); err != nil {
		return err
	}
	if src.Workflow != nil {
		for _, st := range src.Workflow.Steps {
			if err := requireVerifiedForWriteMethod(c, &st.Method); err != nil {
				return err
			}
		}
	}
	m, err := h.monitors.Clone(ctx, currentOrg(c), id)
	if err != nil {
		return mapError(err)
	}
	h.recordOrg(c, audit.MonitorCreated, monitorTarget(m), map[string]any{"type": m.Type, "cloned_from": src.ID.String()})
	return c.JSON(http.StatusCreated, map[string]any{"monitor": m})
}

// startMonitorMaintenance puts one monitor in maintenance from now (POST /monitors/:monitorID/maintenance, {"duration_minutes": n}).
func (h *handlers) startMonitorMaintenance(c *echo.Context) error {
	id, err := monitorID(c)
	if err != nil {
		return err
	}
	var in struct {
		DurationMinutes int `json:"duration_minutes"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	ctx := c.Request().Context()
	m, err := h.monitors.Get(ctx, currentOrg(c), id)
	if err != nil {
		return mapError(err)
	}
	w, err := h.maintenance.StartFor(ctx, currentOrg(c), m.ID, m.Name, in.DurationMinutes)
	if err != nil {
		return mapError(err)
	}
	h.recordOrg(c, audit.MaintenanceScheduled, target{"maintenance_window", w.ID.String(), w.Name}, w.LogDetails())
	h.forgetPublicPages()
	return c.JSON(http.StatusCreated, map[string]any{"maintenance_window": w})
}

// endMonitorMaintenance ends the monitor's own maintenance now (DELETE /monitors/:monitorID/maintenance); windows shared with other monitors
// are left running.
func (h *handlers) endMonitorMaintenance(c *echo.Context) error {
	id, err := monitorID(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	if _, err := h.monitors.Get(ctx, currentOrg(c), id); err != nil {
		return mapError(err)
	}
	ended, err := h.maintenance.EndFor(ctx, currentOrg(c), id)
	if err != nil {
		return mapError(err)
	}
	for _, w := range ended {
		h.recordOrg(c, audit.MaintenanceEnded, target{"maintenance_window", w.ID.String(), w.Name}, nil)
	}
	h.forgetPublicPages()
	return c.JSON(http.StatusOK, map[string]any{"ended": len(ended)})
}
