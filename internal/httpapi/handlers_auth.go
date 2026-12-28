package httpapi

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"

	"hawkeye/internal/account"
	"hawkeye/internal/adconversions"
	"hawkeye/internal/apitokens"
	"hawkeye/internal/attribution"
	"hawkeye/internal/audit"
	"hawkeye/internal/auth"
	"hawkeye/internal/badges"
	"hawkeye/internal/billing"
	"hawkeye/internal/branding"
	"hawkeye/internal/checks"
	"hawkeye/internal/clientlinks"
	"hawkeye/internal/contact"
	"hawkeye/internal/deploys"
	"hawkeye/internal/discovery"
	"hawkeye/internal/dnslookup"
	"hawkeye/internal/domaincheck"
	"hawkeye/internal/domains"
	"hawkeye/internal/emailcheck"
	"hawkeye/internal/headercheck"
	"hawkeye/internal/heartbeats"
	"hawkeye/internal/imports"
	"hawkeye/internal/imports/checkly"
	"hawkeye/internal/imports/uptimerobot"
	"hawkeye/internal/incidentdraft"
	"hawkeye/internal/incidents"
	"hawkeye/internal/invitations"
	"hawkeye/internal/lifecycle"
	"hawkeye/internal/maintenance"
	"hawkeye/internal/milestones"
	"hawkeye/internal/monitors"
	"hawkeye/internal/notifications"
	"hawkeye/internal/oauth"
	"hawkeye/internal/organizations"
	"hawkeye/internal/otlpexport"
	"hawkeye/internal/plans"
	"hawkeye/internal/privatelocations"
	"hawkeye/internal/regions"
	"hawkeye/internal/secrets"
	"hawkeye/internal/sitecheck"
	"hawkeye/internal/socialauth"
	"hawkeye/internal/sslcheck"
	"hawkeye/internal/statuspage"
	"hawkeye/internal/statuspagedomains"
	"hawkeye/internal/twofactor"
	"hawkeye/internal/validation"
	"hawkeye/internal/waitlist"
)

type handlers struct {
	privateLocations *privatelocations.Service
	imports          *imports.Service
	otlpExport       *otlpexport.Service
	otlpClient       *http.Client
	uptimeRobot      func(key string) *uptimerobot.Client
	checkly          func(key string) *checkly.Client
	perOrg           func(scope string, n int, window time.Duration) echo.MiddlewareFunc
	admins           []string // staff email addresses (ADMINS)
	telegramBot      *notifications.TelegramBot
	auth             *auth.Service
	orgs             *organizations.Service
	plans            *plans.Service
	monitors         *monitors.Service
	pool             plans.DB
	db               *pgxpool.Pool
	notifications    *notifications.Service
	maintenance      *maintenance.Service
	deploys          *deploys.Service
	domains          *domains.Service
	statusPages      *statuspage.Service
	clientLinks      *clientlinks.Service
	pageDomains      *statuspagedomains.Service
	appBaseURL       string
	badges           *badges.Service
	heartbeats       *heartbeats.Service
	regions          regions.Set
	billing          *billing.Service
	adConversions    *adconversions.Recorder
	account          *account.Service
	contact          *contact.Service
	invitations      *invitations.Service
	lifecycle        *lifecycle.Service
	milestones       *milestones.Service
	branding         *branding.Service
	sslcheck         *sslcheck.Service
	sitecheck        *sitecheck.Service
	dnslookup        *dnslookup.Service
	domaincheck      *domaincheck.Service
	headercheck      *headercheck.Service
	emailcheck       *emailcheck.Service
	discovery        *discovery.Service     // "set up from your domain" suggestions; nil turns them off
	drafts           *incidentdraft.Service // AI-drafted incident updates; nil when the server has no ANTHROPIC_API_KEY
	aiAnalysis       bool                   // AI incident analysis is available on this server
	log              *slog.Logger
	limits           limiterDeps
	emailPerHour     int
	secureCookies    bool
	apiTokens        *apitokens.Service             // nil turns API keys off (DISABLE_API_KEYS)
	oauth            *oauth.Service                 // OAuth for the MCP server; nil turns connecting apps off
	waitlist         *waitlist.Service              // coming-soon feature waitlists; nil turns them off
	twoFactor        *twofactor.Service             // two-factor sign-in; nil turns its settings off (sign-in still enforces it for accounts that have it)
	audit            *audit.Recorder                // the security log; nil records nothing
	workflowChecker  *checks.Checker                // test runs of multi-step API checks and test requests; nil turns them off
	box              *secrets.Box                   // opens failure snapshots' body excerpts; nil turns that off
	social           map[string]socialauth.Provider // sign-in providers by name (google, github); empty offers none
	tokenRoutes      map[string]bool                // "METHOD /path" of the routes open to API keys
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// bind decodes a JSON body, rejecting malformed input with a 400.
func bind(c *echo.Context, dst any) error {
	if err := c.Bind(dst); err != nil {
		return &APIError{Status: http.StatusBadRequest, Code: "INVALID_JSON", Message: "Request body must be valid JSON."}
	}
	return nil
}

// mapError converts domain errors into API errors; anything unrecognized stays internal.
func mapError(err error) error {
	var ve *validation.Error
	var le *plans.LimitError
	var unset *monitors.ErrSecretsNotSet
	switch {
	case errors.As(err, &unset):
		return &APIError{Status: http.StatusConflict, Code: "SECRETS_NOT_SET",
			Message: "This multi-step API check can't run until its secrets are entered: " + strings.Join(unset.Names, ", ") + ". Edit it in HawkEye to enter them.",
			Details: map[string]any{"secrets": unset.Names}}
	case errors.As(err, &le):
		return limitAPIError(le)
	case errors.Is(err, monitors.ErrNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Monitor not found."}
	case errors.Is(err, monitors.ErrTagNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Tag not found."}
	case errors.Is(err, monitors.ErrTagDuplicate):
		return &APIError{Status: http.StatusConflict, Code: "TAG_EXISTS", Message: "A tag with this name already exists.",
			Details: map[string]any{"fields": map[string]string{"name": "is already used by another tag"}}}
	case errors.Is(err, monitors.ErrTooManyTags):
		return &APIError{Status: http.StatusForbidden, Code: "TAGS_LIMIT",
			Message: "You can have at most 100 tags. Delete one to add another.",
			Details: map[string]any{"limit": monitors.MaxTagsPerOrganization}}
	case errors.As(err, &ve):
		return &APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR",
			Message: "One or more fields are invalid.", Details: map[string]any{"fields": ve.Fields}}
	case errors.Is(err, apitokens.ErrTwoFactorRequired):
		return &APIError{Status: http.StatusForbidden, Code: "TWO_FACTOR_REQUIRED",
			Message: "This organization requires two-factor sign-in, and this key's owner hasn't set it up. Set it up in HawkEye to use the key again."}
	case errors.Is(err, oauth.ErrGrantNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Connected app not found."}
	case errors.Is(err, apitokens.ErrNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "API key not found."}
	case errors.Is(err, apitokens.ErrTooMany):
		return &APIError{Status: http.StatusForbidden, Code: "API_KEYS_LIMIT",
			Message: fmt.Sprintf("An organization can have up to %d API keys. Revoke one you no longer use to create another.", apitokens.MaxLiveKeys)}
	case errors.Is(err, auth.ErrWrongPassword):
		return &APIError{Status: http.StatusForbidden, Code: "WRONG_PASSWORD", Message: "That password is not correct."}
	case errors.Is(err, auth.ErrNoPassword):
		return &APIError{Status: http.StatusConflict, Code: "NO_PASSWORD", Message: "Your account doesn't have a password yet. Set one under Sign-in methods."}
	case errors.Is(err, auth.ErrConfirmationNeeded):
		return &APIError{Status: http.StatusForbidden, Code: "CONFIRMATION_REQUIRED", Message: "Confirm it's you with Google or GitHub first, then try again."}
	case errors.Is(err, auth.ErrLastSignInMethod):
		return &APIError{Status: http.StatusConflict, Code: "LAST_SIGN_IN_METHOD", Message: "This is your only way to sign in. Set a password or connect another account first."}
	case errors.Is(err, auth.ErrIdentityNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "That sign-in method isn't connected."}
	case errors.Is(err, auth.ErrPasswordAlreadySet):
		return &APIError{Status: http.StatusConflict, Code: "PASSWORD_SET", Message: "Your account already has a password. Change it under Password."}
	case errors.Is(err, account.ErrSharedOrganization):
		return &APIError{Status: http.StatusConflict, Code: "OWNS_SHARED_ORGANIZATION",
			Message: "You own an organization that has other members. Transfer ownership to one of them on the Team page (or remove them), so their data is not deleted with your account."}
	case errors.Is(err, auth.ErrInvalidCredentials):
		return &APIError{Status: http.StatusUnauthorized, Code: "INVALID_CREDENTIALS", Message: "Invalid email or password."}
	case errors.Is(err, auth.ErrEmailTaken):
		return &APIError{Status: http.StatusConflict, Code: "EMAIL_TAKEN", Message: "An account with this email already exists."}
	case errors.Is(err, auth.ErrInvalidToken), errors.Is(err, lifecycle.ErrInvalidToken):
		return &APIError{Status: http.StatusBadRequest, Code: "INVALID_TOKEN", Message: "This link is invalid or has expired."}
	case errors.Is(err, billing.ErrNotConfigured):
		return &APIError{Status: http.StatusServiceUnavailable, Code: "BILLING_NOT_CONFIGURED", Message: "Billing is not available on this server yet."}
	case errors.Is(err, billing.ErrPriceMismatch):
		return &APIError{Status: http.StatusServiceUnavailable, Code: "PLAN_UNAVAILABLE", Message: "This plan can't be purchased right now. We've been notified and are fixing it; please try again later."}
	case errors.Is(err, billing.ErrAlreadySubscribed):
		return &APIError{Status: http.StatusConflict, Code: "ALREADY_SUBSCRIBED", Message: "This organization already has a paid plan. Use Manage billing to change it."}
	case errors.Is(err, billing.ErrNoCustomer):
		return &APIError{Status: http.StatusConflict, Code: "NO_BILLING_ACCOUNT", Message: "There is no billing account yet. Choose a plan first."}
	case errors.Is(err, billing.ErrNoSubscription):
		return &APIError{Status: http.StatusConflict, Code: "NO_ACTIVE_SUBSCRIPTION", Message: "There is no active subscription."}
	case errors.Is(err, incidents.ErrIncidentNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Incident not found."}
	case errors.Is(err, incidents.ErrUpdateNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Update not found."}
	case errors.Is(err, clientlinks.ErrNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Client link not found."}
	case errors.Is(err, statuspage.ErrNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Status page not found."}
	case errors.Is(err, statuspagedomains.ErrNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "This status page has no custom domain."}
	case errors.Is(err, statuspagedomains.ErrNoPage):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Status page not found."}
	case errors.Is(err, statuspagedomains.ErrHostnameInUse):
		return &APIError{Status: http.StatusConflict, Code: "DOMAIN_IN_USE", Message: "That domain is already used by another HawkEye status page.",
			Details: map[string]any{"fields": map[string]string{"hostname": "is already used by another HawkEye status page"}}}
	case errors.Is(err, statuspagedomains.ErrHostnameOnOtherPage):
		return &APIError{Status: http.StatusConflict, Code: "DOMAIN_ON_OTHER_PAGE", Message: "That domain is already set on another of your status pages.",
			Details: map[string]any{"fields": map[string]string{"hostname": "is already set on another of your status pages"}}}
	case errors.Is(err, statuspage.ErrSlugTaken):
		return &APIError{Status: http.StatusConflict, Code: "SLUG_TAKEN", Message: "That status page address is already taken. Choose another.",
			Details: map[string]any{"fields": map[string]string{"slug": "is already taken"}}}
	case errors.Is(err, incidents.ErrDNSChangeNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "No open DNS change with that ID: it may already have been accepted or changed back."}
	case errors.Is(err, deploys.ErrNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND",
			Message: "Deploy not found. Start one with POST /deploys first (\"latest\" means the newest deploy started with this key in the last day)."}
	case errors.Is(err, deploys.ErrTooMany):
		return &APIError{Status: http.StatusTooManyRequests, Code: "RATE_LIMITED",
			Message: "At most 30 deploys can be started in an hour. Starting one again for the same monitors extends it instead."}
	case errors.Is(err, maintenance.ErrNothingToEnd):
		return &APIError{Status: http.StatusConflict, Code: "NO_MAINTENANCE_TO_END",
			Message: "This monitor's maintenance also covers other monitors: end it on the Maintenance page."}
	case errors.Is(err, maintenance.ErrNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Maintenance window not found."}
	case errors.Is(err, maintenance.ErrTooMany):
		return &APIError{Status: http.StatusForbidden, Code: "MAINTENANCE_WINDOWS_LIMIT",
			Message: "You can have at most 50 maintenance windows. Delete one to add another.",
			Details: map[string]any{"limit": maintenance.MaxWindowsPerOrganization}}
	case errors.Is(err, domains.ErrNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Domain not found."}
	case errors.Is(err, domains.ErrInUse):
		return &APIError{Status: http.StatusConflict, Code: "DOMAIN_IN_USE",
			Message: "Your monitors use this domain, so it is tracked automatically. It disappears when no monitor uses it any more."}
	case errors.Is(err, notifications.ErrNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Notification setting not found."}
	case errors.Is(err, notifications.ErrDuplicate):
		return &APIError{Status: http.StatusConflict, Code: "DESTINATION_EXISTS", Message: "This destination is already receiving alerts."}
	case errors.Is(err, notifications.ErrTooMany):
		return &APIError{Status: http.StatusForbidden, Code: "NOTIFICATION_SETTINGS_LIMIT",
			Message: "You can have at most 10 alert destinations. Remove one to add another.",
			Details: map[string]any{"limit": notifications.MaxSettingsPerOrganization}}
	case errors.Is(err, badges.ErrNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Monitor not found."}
	case errors.Is(err, invitations.ErrConfirmMismatch):
		return mapError(validation.New("confirm_name", "must be the organization's name, exactly"))
	case errors.Is(err, invitations.ErrNewOwnerNotVerified):
		return &APIError{Status: http.StatusConflict, Code: "NEW_OWNER_NOT_VERIFIED", Message: "That member has not confirmed their email address yet. Ask them to confirm it, then try again."}
	case errors.Is(err, notifications.ErrTelegramUnavailable):
		return &APIError{Status: http.StatusServiceUnavailable, Code: "TELEGRAM_UNAVAILABLE", Message: "Connecting Telegram is not available right now. Try again in a few minutes, or use your own bot."}
	case errors.Is(err, notifications.ErrInvalidToken):
		return &APIError{Status: http.StatusBadRequest, Code: "INVALID_TOKEN", Message: "This link is invalid or has expired."}
	case errors.Is(err, invitations.ErrAlreadyMember):
		return &APIError{Status: http.StatusConflict, Code: "ALREADY_MEMBER", Message: "That person is already on your team."}
	case errors.Is(err, invitations.ErrInvalidToken):
		return &APIError{Status: http.StatusBadRequest, Code: "INVALID_TOKEN", Message: "This invitation is invalid or has expired. Ask the person who invited you to send a new one."}
	case errors.Is(err, invitations.ErrWrongAccount):
		return &APIError{Status: http.StatusForbidden, Code: "INVITATION_EMAIL_MISMATCH",
			Message: "This invitation was sent to a different email address. Sign in with that address to accept it."}
	case errors.Is(err, invitations.ErrEmailNotVerified):
		return &APIError{Status: http.StatusForbidden, Code: "EMAIL_NOT_VERIFIED", Message: "Verify your email address to accept this invitation."}
	case errors.Is(err, invitations.ErrNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Invitation not found."}
	case errors.Is(err, invitations.ErrSendFailed):
		return &APIError{Status: http.StatusServiceUnavailable, Code: "INVITE_UNAVAILABLE", Message: "We couldn't send the invitation email. Try again in a few minutes."}
	case errors.Is(err, organizations.ErrMemberNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Member not found."}
	case errors.Is(err, organizations.ErrOwnerProtected):
		return &APIError{Status: http.StatusConflict, Code: "OWNER_PROTECTED", Message: "The owner of an organization can't be removed, and can't leave it."}
	case errors.Is(err, organizations.ErrNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Organization not found."}
	case errors.Is(err, organizations.ErrForbidden):
		return &APIError{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "You do not have permission to do this."}
	}
	return err
}

func (h *handlers) register(c *echo.Context) error {
	var in struct {
		credentials
		// How the person found HawkEye, as their browser remembered it. Optional; anything unacceptable in it is dropped, never refused.
		Attribution *attribution.Attribution `json:"attribution"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	u, session, err := h.auth.Register(c.Request().Context(), in.Email, in.Password, in.Attribution)
	if err != nil {
		return mapError(err)
	}
	h.setSessionCookie(c, session)
	// OpenAI Ads hears of the sign-up from the browser pixel and from us; both send this id, so it is counted once.
	if err := h.adConversions.Registration(c.Request().Context(), adconversions.FromRequest(c.Request()), u.ID); err != nil {
		h.log.WarnContext(c.Request().Context(), "could not record the sign-up for OpenAI Ads", "error", err)
	}
	return c.JSON(http.StatusCreated, map[string]any{"user": u, "conversion_event_id": adconversions.RegistrationEventID(u.ID)})
}

func (h *handlers) login(c *echo.Context) error {
	var in credentials
	if err := bind(c, &in); err != nil {
		return err
	}
	if h.limits.l != nil && !h.limits.allow(c, "login-account", in.Email, loginAttemptsPerHour, time.Hour) {
		return errRateLimited
	}
	u, session, err := h.auth.Login(c.Request().Context(), in.Email, in.Password)
	if handled, rerr := h.secondFactorChallenge(c, err); handled {
		return rerr
	}
	if err != nil {
		return mapError(err)
	}
	h.setSessionCookie(c, session)
	return c.JSON(http.StatusOK, map[string]any{"user": u})
}

func (h *handlers) logout(c *echo.Context) error {
	if cookie, err := c.Cookie(sessionCookie); err == nil {
		if err := h.auth.Logout(c.Request().Context(), cookie.Value); err != nil {
			return err
		}
	}
	h.clearSessionCookie(c)
	return c.NoContent(http.StatusNoContent)
}

func (h *handlers) forgotPassword(c *echo.Context) error {
	var in struct {
		Email string `json:"email"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	// Each address may trigger only a few reset emails per hour (no mail-bombing a victim). The response is identical either way.
	if h.emailBudget(c, "forgot", in.Email) {
		if err := h.auth.ForgotPassword(c.Request().Context(), in.Email); err != nil {
			return err
		}
	}
	// Same response whether or not the account exists.
	return c.JSON(http.StatusAccepted, map[string]string{"status": "If the account exists, a reset email has been sent."})
}

func (h *handlers) resetPassword(c *echo.Context) error {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
		// Left out, the reset revokes API keys and connected apps: the safe choice is the default.
		KeepAPIAccess bool `json:"keep_api_access"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	if err := h.auth.ResetPassword(c.Request().Context(), in.Token, in.Password, in.KeepAPIAccess); err != nil {
		return mapError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *handlers) verifyEmail(c *echo.Context) error {
	var in struct {
		Token string `json:"token"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	if err := h.auth.VerifyEmail(c.Request().Context(), in.Token); err != nil {
		return mapError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *handlers) resendVerification(c *echo.Context) error {
	if !h.emailBudget(c, "verify", currentUser(c).Email) {
		c.Response().Header().Set("Retry-After", "3600")
		return errRateLimited
	}
	if err := h.auth.ResendVerification(c.Request().Context(), currentUser(c)); err != nil {
		return err
	}
	return c.NoContent(http.StatusAccepted)
}

// meOrganization is an organization as /auth/me lists it: the caller's role, and what its two-factor requirement means for them.
type meOrganization struct {
	organizations.Organization
	twofactor.Requirement
}

func (h *handlers) me(c *echo.Context) error {
	u := currentUser(c)
	ctx := c.Request().Context()
	orgs, err := h.orgs.List(ctx, u.ID)
	if err != nil {
		return err
	}
	reqs := map[uuid.UUID]twofactor.Requirement{}
	var tf *twofactor.Status
	if h.twoFactor != nil {
		if reqs, err = h.twoFactor.ForUser(ctx, u.ID); err != nil {
			return err
		}
		st, err := h.twoFactor.Status(ctx, u.ID)
		if err != nil {
			return err
		}
		tf = &st
	}
	out := make([]meOrganization, len(orgs))
	for i, o := range orgs {
		out[i] = meOrganization{o, reqs[o.ID]}
	}
	return c.JSON(http.StatusOK, map[string]any{"user": u, "organizations": out, "two_factor": tf})
}
