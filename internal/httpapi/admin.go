package httpapi

import (
	"net/http"
	"slices"
	"strings"

	"github.com/labstack/echo/v5"

	"hawkeye/internal/admin"
	"hawkeye/internal/audit"
)

// The staff page (docs/plan-admin-and-ai-feedback.md). Staff means a signed-in session (never an API key or OAuth token), a verified email address
// listed in ADMINS, and two-factor sign-in turned on. Everyone else, including a listed person without two-factor, gets exactly the 404 of an unknown
// path, so the page tells nobody it exists. Each request checks again, so losing any of the three closes it on the next request.
func (h *handlers) requireStaff(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if len(h.admins) == 0 || hasAuthorization(c) {
			return echo.ErrNotFound
		}
		cookie, err := c.Cookie(sessionCookie)
		if err != nil {
			return echo.ErrNotFound
		}
		ctx := c.Request().Context()
		u, err := h.auth.Authenticate(ctx, cookie.Value)
		if err != nil || !u.EmailVerified() || !slices.Contains(h.admins, strings.ToLower(u.Email)) || h.twoFactor == nil {
			return echo.ErrNotFound
		}
		on, err := h.twoFactor.Enabled(ctx, u.ID)
		if err != nil || !on {
			return echo.ErrNotFound
		}
		c.Set(userKey, u)
		return next(c)
	}
}

// adminOverview is everything the staff page shows. Opening it is recorded in the staff member's own security log.
func (h *handlers) adminOverview(c *echo.Context) error {
	o, err := admin.Load(c.Request().Context(), h.pool)
	if err != nil {
		return err
	}
	h.recordAccount(c, audit.AdminViewed, nil)
	return c.JSON(http.StatusOK, o)
}
