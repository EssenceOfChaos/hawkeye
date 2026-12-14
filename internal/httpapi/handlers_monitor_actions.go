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
