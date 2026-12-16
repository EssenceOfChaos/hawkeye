package httpapi

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/labstack/echo/v5"

	"hawkeye/internal/audit"
	"hawkeye/internal/otlpexport"
)

// OTLP export (internal/otlpexport, docs/plan-tracing.md step 3): HawkEye sends each check of a monitor with trace context as spans to the
// organization's OpenTelemetry endpoint. One endpoint per organization, set by the owner; Pro and Agency plans.

// otlpExportSetting returns the setting (null when there is none) and whether the plan includes the export. Header values are never returned.
func (h *handlers) otlpExportSetting(c *echo.Context) error {
	ctx := c.Request().Context()
	p, err := h.plans.Plan(ctx, h.pool, currentOrg(c))
	if err != nil {
		return err
	}
	var setting *otlpexport.Setting
	switch st, err := h.otlpExport.Get(ctx, currentOrg(c)); {
	case errors.Is(err, otlpexport.ErrNotSet):
	case err != nil:
		return err
	default:
		setting = &st
	}
	return c.JSON(http.StatusOK, map[string]any{"included": p.OTLPExportEnabled, "setting": setting})
}

func (h *handlers) setOTLPExport(c *echo.Context) error {
	var in otlpexport.Input
	if err := bind(c, &in); err != nil {
		return err
	}
	ctx := c.Request().Context()
	if in.Enabled == nil || *in.Enabled {
		if err := h.plans.CanUseOTLPExport(ctx, h.pool, currentOrg(c)); err != nil {
			return mapError(err)
		}
	}
	st, err := h.otlpExport.Save(ctx, currentOrg(c), in)
	if err != nil {
		return mapError(err)
	}
	h.recordOrg(c, audit.OTLPExportSetting, target{}, map[string]any{"enabled": st.Enabled, "endpoint": endpointHost(st.Endpoint),
		"headers": len(st.Headers)})
	return h.otlpExportSetting(c)
}

func (h *handlers) deleteOTLPExport(c *echo.Context) error {
	ctx := c.Request().Context()
	st, err := h.otlpExport.Get(ctx, currentOrg(c))
	if errors.Is(err, otlpexport.ErrNotSet) {
		return c.NoContent(http.StatusNoContent)
	}
	if err != nil {
		return err
	}
	if err := h.otlpExport.Delete(ctx, currentOrg(c)); err != nil {
		return err
	}
	h.recordOrg(c, audit.OTLPExportRemoved, target{}, map[string]any{"endpoint": endpointHost(st.Endpoint)})
	return c.NoContent(http.StatusNoContent)
}

// testOTLPExport sends one test span now and answers with what the endpoint said.
func (h *handlers) testOTLPExport(c *echo.Context) error {
	ctx := c.Request().Context()
	if err := h.plans.CanUseOTLPExport(ctx, h.pool, currentOrg(c)); err != nil {
		return mapError(err)
	}
	o, err := h.otlpExport.Test(ctx, h.otlpClient, currentOrg(c))
	if errors.Is(err, otlpexport.ErrNotSet) {
		return &APIError{Status: http.StatusConflict, Code: "OTLP_EXPORT_NOT_SET", Message: "Save an endpoint before sending a test span."}
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, o)
}

// endpointHost is what the security log keeps of an endpoint: its host, enough to tell endpoints apart.
func endpointHost(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return u.Hostname()
}
