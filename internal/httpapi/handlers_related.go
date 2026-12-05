package httpapi

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"hawkeye/internal/incidents"
)

// incidentRelated lists the organization's other outages that share a cause with the incident and started within 30 minutes of it, grouped by
// what they share (docs/plan-shared-cause-grouping.md). Anyone who can see the incident can see them: they are the same organization's.
func (h *handlers) incidentRelated(c *echo.Context) error {
	id, err := incidentID(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	if _, err := incidents.Get(ctx, h.db, currentOrg(c), id); err != nil {
		return mapError(err)
	}
	groups, err := incidents.Related(ctx, h.db, currentOrg(c), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"related": groups})
}
