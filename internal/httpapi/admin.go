package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"hawkeye/internal/admin"
	"hawkeye/internal/audit"
	"hawkeye/internal/monitors"
	"hawkeye/internal/privatelocations"
	"hawkeye/internal/validation"
	"hawkeye/internal/waitlist"
)

// The staff page (docs/plan-admin-and-ai-feedback.md). Staff means a signed-in session (never an API key or OAuth token), a verified email address
// listed in ADMINS, and two-factor sign-in turned on. Everyone else, including a listed person without two-factor, gets exactly the 404 of an unknown
// path, so the page tells nobody it exists. Each request checks again, so losing any of the three closes it on the next request.
func (h *handlers) requireStaff(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if len(h.admins) == 0 || hasAuthorization(c) {
			return errUnknownPath
		}
		cookie, err := c.Cookie(sessionCookie)
		if err != nil {
			return errUnknownPath
		}
		ctx := c.Request().Context()
		u, err := h.auth.Authenticate(ctx, cookie.Value)
		if err != nil || !u.EmailVerified() || !slices.Contains(h.admins, strings.ToLower(u.Email)) {
			return errUnknownPath
		}
		// Two-factor must be on, and this session must have been signed in since it was: a session signed in with only a password before then (an
		// old laptop, a stolen cookie) keeps working elsewhere in the app, but not here.
		ok, err := h.auth.SignedInWithTwoFactor(ctx, cookie.Value)
		if err != nil || !ok {
			return errUnknownPath
		}
		c.Set(userKey, u)
		return next(c)
	}
}

// errUnknownPath is what every unknown API path answers (the RouteNotFound handler), and so what the staff routes answer to everyone else.
var errUnknownPath = &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Not found."}

// adminOverview is everything the staff page shows. Opening it is recorded in the staff member's own security log.
func (h *handlers) adminOverview(c *echo.Context) error {
	o, err := admin.Load(c.Request().Context(), h.pool)
	if err != nil {
		return err
	}
	h.recordAccount(c, audit.AdminViewed, nil)
	return c.JSON(http.StatusOK, o)
}

// adminAnnouncementPreview shows what announcing a feature's launch would send, and to how many people.
func (h *handlers) adminAnnouncementPreview(c *echo.Context) error {
	feature, err := h.waitlistFeature(c)
	if err != nil {
		return err
	}
	p, err := h.waitlist.Preview(c.Request().Context(), feature)
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, map[string]any{"recipients": p.Recipients, "subject": p.Message.Subject, "text": p.Message.Text})
}

// adminAnnounce announces a feature's launch to its waitlist. The body repeats the number of people the preview showed, so a preview that went
// stale (someone confirmed since) is refused instead of sending to people the staff member didn't count. The emails go out in the background.
func (h *handlers) adminAnnounce(c *echo.Context) error {
	feature, err := h.waitlistFeature(c)
	if err != nil {
		return err
	}
	var in struct {
		Recipients int `json:"recipients"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	a, err := h.waitlist.Announce(c.Request().Context(), feature, currentUser(c).ID, in.Recipients)
	switch {
	case errors.Is(err, waitlist.ErrAlreadyAnnounced):
		return &APIError{Status: http.StatusConflict, Code: "ALREADY_ANNOUNCED", Message: "This feature's launch was already announced."}
	case errors.Is(err, waitlist.ErrRecipientsChanged):
		return &APIError{Status: http.StatusConflict, Code: "RECIPIENTS_CHANGED", Message: "The number of people changed. Check the preview again."}
	case err != nil:
		return mapError(err)
	}
	h.recordAccount(c, audit.WaitlistAnnounced, map[string]any{"feature": feature, "recipients": a.Recipients})
	return c.JSON(http.StatusAccepted, a)
}

// waitlistFeature is the :feature of a staff waitlist route: a 404 for anything that isn't a coming-soon feature, or when the waitlist is off.
func (h *handlers) waitlistFeature(c *echo.Context) (string, error) {
	f := c.Param("feature")
	if _, ok := waitlist.Features[f]; !ok || h.waitlist == nil {
		return "", errUnknownPath
	}
	return f, nil
}

// adminAdvisoryPreview shows what a security notice about the agent would send, and to how many owners (docs/plan-private-locations.md): the
// owners of every organization with an agent older than the fixed version, or one that hasn't reported a version yet.
func (h *handlers) adminAdvisoryPreview(c *echo.Context) error {
	var in privatelocations.AdvisoryDraft
	if err := bind(c, &in); err != nil {
		return err
	}
	p, err := privatelocations.PreviewAdvisory(c.Request().Context(), h.db, h.appBaseURL, in)
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, map[string]any{"organizations": p.Organizations, "recipients": p.Recipients, "subject": p.Message.Subject,
		"text": p.Message.Text})
}

// adminSendAdvisory sends a security notice about the agent. As with launch announcements, the body repeats the number of owners the preview
// showed, and a preview that went stale is refused. The emails go out in the background (privatelocations.AdvisoryJob).
func (h *handlers) adminSendAdvisory(c *echo.Context) error {
	var in struct {
		privatelocations.AdvisoryDraft
		Recipients int `json:"recipients"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	a, err := privatelocations.SendAdvisory(c.Request().Context(), h.db, in.AdvisoryDraft, currentUser(c).ID, in.Recipients)
	switch {
	case errors.Is(err, privatelocations.ErrAdvisorySending):
		return &APIError{Status: http.StatusConflict, Code: "ADVISORY_SENDING", Message: "The last security notice is still being sent. Wait for it to finish."}
	case errors.Is(err, privatelocations.ErrAdvisoryRecipientsChanged):
		return &APIError{Status: http.StatusConflict, Code: "RECIPIENTS_CHANGED", Message: "The number of people changed. Check the preview again."}
	case err != nil:
		return mapError(err)
	}
	h.recordAccount(c, audit.AgentAdvisorySent, map[string]any{"title": a.Title, "fixed_version": a.FixedVersion, "recipients": a.Recipients})
	return c.JSON(http.StatusAccepted, a)
}

// adminFindAccountLimits finds accounts by organization ID or owner's email address, with their limits.
func (h *handlers) adminFindAccountLimits(c *echo.Context) error {
	var in struct {
		Account string `json:"account"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	found, err := admin.FindAccountLimits(c.Request().Context(), h.pool, in.Account)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"accounts": found})
}

// adminSetAccountLimit raises one limit for one account (null: the plan's again). It is recorded in the staff member's log, and in the
// organization's as HawkEye's change: customers see what changed, not which person did it or from where.
func (h *handlers) adminSetAccountLimit(c *echo.Context) error {
	var in struct {
		OrganizationID uuid.UUID              `json:"organization_id"`
		Limit          string                 `json:"limit"`
		Value          monitors.Nullable[int] `json:"value"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	if !in.Value.Set { // left out by mistake, which must not remove a customer's limit
		return mapError(validation.New("value", "is required (null for the plan's limit)"))
	}
	ctx := c.Request().Context()
	now, before, err := admin.SetAccountLimit(ctx, h.db, in.OrganizationID, in.Limit, in.Value.Value)
	switch {
	case errors.Is(err, admin.ErrNoOrganization):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "No organization has this ID."}
	case errors.Is(err, admin.ErrNoSuchLimit):
		return &APIError{Status: http.StatusConflict, Code: "NO_SUCH_LIMIT", Message: "This account's plan doesn't limit this, so there is nothing to raise."}
	case errors.Is(err, admin.ErrSubscriptionEnded):
		return &APIError{Status: http.StatusConflict, Code: "SUBSCRIPTION_ENDED", Message: "This account isn't paying for its plan now, so it has the Free plan's limits."}
	case err != nil:
		return mapError(err)
	}
	if v := in.Value.Value; before == v || (before != nil && v != nil && *before == *v) {
		return c.JSON(http.StatusOK, now) // nothing changed, so nothing to log
	}
	h.recordAccount(c, audit.AccountLimitSet, map[string]any{"organization": now.Org, "limit": in.Limit, "from": before, "to": in.Value.Value})
	h.audit.Record(audit.WithRequest(ctx, audit.Request{}), audit.Event{Action: audit.AccountLimitChanged, OrganizationID: now.ID,
		Details: map[string]any{"limit": in.Limit, "from": before, "to": in.Value.Value}})
	return c.JSON(http.StatusOK, now)
}
