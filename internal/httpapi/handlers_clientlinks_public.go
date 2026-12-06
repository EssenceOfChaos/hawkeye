package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"hawkeye/internal/branding"
	"hawkeye/internal/clientlinks"
	"hawkeye/internal/plans"
	"hawkeye/internal/reportpdf"
	"hawkeye/internal/reports"
)

// The public side of client links (docs/plan-client-links.md): the page's content, the agency's logo and monthly reports. The page's address
// carries the token in its fragment (/client#<token>), which browsers never send anywhere; the page sends it here as ?token=, which the access
// log redacts. Unknown, revoked, replaced and expired tokens all get the same 404.

// errNoClientLink is the one answer for every token that doesn't lead to a live link.
var errNoClientLink = &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "This link isn't available. Ask whoever sent it to you for a new one."}

// clientLinkHeaders keeps the token's address out of shared caches, search engines and other sites' logs.
func clientLinkHeaders(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		h := c.Response().Header()
		h.Set("Cache-Control", "private, no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Robots-Tag", "noindex, nofollow")
		return next(c)
	}
}

func (h *handlers) publicClientLink(c *echo.Context) error {
	v, err := h.clientLinks.View(c.Request().Context(), c.QueryParam("token"))
	if errors.Is(err, clientlinks.ErrNoLink) {
		return errNoClientLink
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"client_link": v})
}

// publicClientLinkLogo is the agency's report logo, on plans with branded reports.
func (h *handlers) publicClientLinkLogo(c *echo.Context) error {
	ctx := c.Request().Context()
	link, err := h.clientLinks.Resolve(ctx, c.QueryParam("token"))
	if errors.Is(err, clientlinks.ErrNoLink) {
		return errNoClientLink
	}
	if err != nil {
		return err
	}
	p, err := plans.EffectivePlan(ctx, h.db, link.OrgID)
	if err != nil {
		return err
	}
	if !p.BrandedReportsEnabled {
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "No logo."}
	}
	data, ctype, err := h.branding.Logo(ctx, link.OrgID)
	if errors.Is(err, branding.ErrNoLogo) {
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "No logo."}
	}
	if err != nil {
		return err
	}
	c.Response().Header().Set("X-Content-Type-Options", "nosniff")
	c.Response().Header().Set("Content-Security-Policy", "default-src 'none'")
	return c.Blob(http.StatusOK, ctype, data)
}

// publicClientLinkReport is one monitor's monthly PDF: only for a monitor the link shows now, a month the page offers, and while the link offers
// reports and the plan has them.
func (h *handlers) publicClientLinkReport(c *echo.Context) error {
	ctx := c.Request().Context()
	link, err := h.clientLinks.Resolve(ctx, c.QueryParam("token"))
	if errors.Is(err, clientlinks.ErrNoLink) {
		return errNoClientLink
	}
	if err != nil {
		return err
	}
	noReport := &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "There's no such report on this page."}
	monitorID, err := uuid.Parse(c.Param("monitorID"))
	if err != nil || !link.ShowReports {
		return noReport
	}
	p, err := plans.EffectivePlan(ctx, h.db, link.OrgID)
	if err != nil {
		return err
	}
	if !p.ReportsEnabled {
		return noReport
	}
	now := time.Now()
	month, err := reports.ParseMonth(c.Param("month"))
	if err != nil || !slices.Contains(clientlinks.ReportMonthsFor(now, p.HistoryRetentionDays), month.Format("2006-01")) {
		return noReport
	}
	if ok, err := h.clientLinks.HasMonitor(ctx, link, monitorID); err != nil {
		return err
	} else if !ok {
		return noReport
	}
	m, err := reports.BuildMonthly(ctx, h.db, link.OrgID, monitorID, month, now, p.HistoryRetentionDays)
	if errors.Is(err, reports.ErrMonitorNotFound) {
		return noReport
	}
	if err != nil {
		return mapError(err)
	}
	brand, err := h.branding.Brand(ctx, link.OrgID, p.BrandedReportsEnabled)
	if err != nil {
		return err
	}
	pdf, err := reportpdf.Render(m, brand)
	if err != nil {
		return err
	}
	c.Response().Header().Set("Content-Disposition", `attachment; filename="`+reportpdf.Filename(m.Name, m.Month)+`"`)
	return c.Blob(http.StatusOK, "application/pdf", pdf)
}
