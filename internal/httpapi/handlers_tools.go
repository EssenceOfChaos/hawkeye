package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/labstack/echo/v5"

	"hawkeye/internal/dnslookup"
	"hawkeye/internal/domaincheck"
	"hawkeye/internal/headercheck"
	"hawkeye/internal/sitecheck"
	"hawkeye/internal/sslcheck"
)

// sslCheck is the free SSL certificate checker: anyone may ask for the certificate a public host presents on port 443. It is a POST so a
// page, crawler or prefetch cannot trigger a connection to a third party just by being loaded. The per-IP limits are applied by middleware
// in front of it; the per-host limit, the concurrency cap and the cache are inside sslcheck. It never returns anything the host sent
// except what is in its certificate, and it does not persist the host that was asked about.
func (h *handlers) sslCheck(c *echo.Context) error {
	if h.sslcheck == nil {
		return &APIError{Status: http.StatusServiceUnavailable, Code: "TOOL_UNAVAILABLE", Message: "The SSL checker is not available right now."}
	}
	var in struct {
		Host string `json:"host"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	ctx := c.Request().Context()
	start := time.Now()
	report, err := h.sslcheck.Inspect(ctx, in.Host)
	if err != nil {
		return h.toolFailed(c, "ssl check", in.Host, start, err)
	}
	h.log.InfoContext(ctx, "ssl check", "outcome", report.Status, "duration_ms", time.Since(start).Milliseconds())
	return c.JSON(http.StatusOK, report)
}

// toolFailed logs a failed check (its outcome and duration; the host only at debug level, as it is not needed to run the service) and returns
// what the visitor is told. An error that is not one of the expected ones is returned as it is, so the API's error handler logs and reports it.
func (h *handlers) toolFailed(c *echo.Context, what, host string, start time.Time, err error) error {
	ctx := c.Request().Context()
	out := toolError(c, err)
	var apiErr *APIError
	if !errors.As(out, &apiErr) {
		return out
	}
	h.log.InfoContext(ctx, what, "outcome", apiErr.Code, "duration_ms", time.Since(start).Milliseconds())
	h.log.DebugContext(ctx, what+" host", "host", host, "outcome", apiErr.Code)
	return apiErr
}

// toolError turns an error from a free tool's checker into a message a visitor can act on. Statuses: 400 the input is not a checkable name;
// 422 the host is fine as input but cannot be checked (not found, no HTTPS, not allowed); 429/503/504 limits and timeouts. Anything unexpected
// is returned unchanged.
func toolError(c *echo.Context, err error) error {
	if e := setupError(err); e != nil {
		return e
	}
	var invalid *sslcheck.InvalidHostError
	var limited *sslcheck.TargetLimitedError
	var unavailable *domaincheck.UnavailableError
	var unreachable *headercheck.UnreachableError
	switch {
	case errors.As(err, &invalid):
		return &APIError{Status: http.StatusBadRequest, Code: "INVALID_HOST", Message: invalid.Reason}
	case errors.As(err, &limited):
		secs := int(limited.RetryAfter/time.Second) + 1
		c.Response().Header().Set("Retry-After", strconv.Itoa(secs))
		return &APIError{Status: http.StatusTooManyRequests, Code: "HOST_RATE_LIMITED",
			Message: "That domain has been checked several times recently. Please try again in " + waitText(limited.RetryAfter) + "."}
	case errors.Is(err, sslcheck.ErrBlocked), errors.Is(err, sitecheck.ErrBlocked), errors.Is(err, headercheck.ErrBlocked):
		return &APIError{Status: http.StatusUnprocessableEntity, Code: "HOST_NOT_ALLOWED", Message: "We can only check publicly reachable websites."}
	case errors.Is(err, sslcheck.ErrNotFound), errors.Is(err, headercheck.ErrNotFound):
		return &APIError{Status: http.StatusUnprocessableEntity, Code: "HOST_NOT_FOUND", Message: "We could not find that domain. Check the spelling and try again."}
	case errors.Is(err, dnslookup.ErrNotFound):
		return &APIError{Status: http.StatusUnprocessableEntity, Code: "HOST_NOT_FOUND", Message: "That domain does not exist in DNS. Check the spelling, and if it is yours, check that its registration has not expired."}
	case errors.Is(err, domaincheck.ErrNotRegistered):
		return &APIError{Status: http.StatusUnprocessableEntity, Code: "DOMAIN_NOT_REGISTERED", Message: "The registry has no record of that domain, so it is probably not registered. Check the spelling: if it is right, the name may be available to register."}
	case errors.As(err, &unreachable):
		if unreachable.Reason == headercheck.ReasonTimeout {
			return &APIError{Status: http.StatusGatewayTimeout, Code: "HOST_TIMEOUT", Message: "The server did not answer in time."}
		}
		return &APIError{Status: http.StatusUnprocessableEntity, Code: "SITE_UNREACHABLE", Message: unreachableText[unreachable.Reason]}
	case errors.As(err, &unavailable):
		return &APIError{Status: http.StatusUnprocessableEntity, Code: "EXPIRY_UNAVAILABLE", Message: unavailable.Reason}
	case errors.Is(err, domaincheck.ErrUnreachable):
		c.Response().Header().Set("Retry-After", "60")
		return &APIError{Status: http.StatusServiceUnavailable, Code: "REGISTRY_UNREACHABLE", Message: "The domain's registry did not answer. Please try again in a few minutes."}
	case errors.Is(err, domaincheck.ErrRegistryBusy):
		c.Response().Header().Set("Retry-After", "60")
		return &APIError{Status: http.StatusServiceUnavailable, Code: "REGISTRY_BUSY", Message: "Many domains with this ending were looked up in the last minute, and we keep our requests to each registry low. Please try again in a minute."}
	case errors.Is(err, dnslookup.ErrUnavailable):
		c.Response().Header().Set("Retry-After", "10")
		return &APIError{Status: http.StatusServiceUnavailable, Code: "RESOLVERS_UNAVAILABLE", Message: "The public DNS resolvers we ask did not answer. Please try again in a moment."}
	case errors.Is(err, sslcheck.ErrConnect):
		return &APIError{Status: http.StatusUnprocessableEntity, Code: "CONNECT_FAILED", Message: "We could not connect to that domain on port 443. The server may be down, or it may not offer HTTPS."}
	case errors.Is(err, sslcheck.ErrNoTLS):
		return &APIError{Status: http.StatusUnprocessableEntity, Code: "NO_TLS", Message: "The server answered on port 443 but did not complete a secure (TLS) connection. Servers that only support TLS 1.1 or older cannot be checked."}
	case errors.Is(err, sslcheck.ErrTimeout), errors.Is(err, context.DeadlineExceeded):
		return &APIError{Status: http.StatusGatewayTimeout, Code: "HOST_TIMEOUT", Message: "The server did not answer in time."}
	case errors.Is(err, context.Canceled):
		// The visitor left before the answer was ready: nothing will read this, and it is not an error worth reporting.
		return &APIError{Status: http.StatusRequestTimeout, Code: "REQUEST_CANCELED", Message: "The request was canceled."}
	case errors.Is(err, sslcheck.ErrBusy):
		c.Response().Header().Set("Retry-After", "5")
		return &APIError{Status: http.StatusServiceUnavailable, Code: "BUSY", Message: "The checker is busy right now. Please try again in a few seconds."}
	}
	return err
}

// unreachableText says why the security headers checker could not read a site.
var unreachableText = map[string]string{
	headercheck.ReasonConnect:  "We could not connect to that website. It may be down, or not accept connections on ports 443 and 80.",
	headercheck.ReasonTLS:      "The website's HTTPS connection failed (its certificate may be invalid or expired). Check it with the SSL Certificate Checker.",
	headercheck.ReasonRedirect: "The website redirected too many times, or to an address we do not follow.",
	headercheck.ReasonOther:    "The website did not give a usable answer.",
}

// waitText is a wait as a visitor reads it: "a minute", "8 minutes".
func waitText(d time.Duration) string {
	m := int((d + time.Minute - 1) / time.Minute)
	if m <= 1 {
		return "a minute"
	}
	return strconv.Itoa(m) + " minutes"
}

// siteCheck is the free website status checker ("is it down?"): anyone may ask whether a public site answers, from our server. The same
// protections as sslCheck apply (POST with CSRF, per-IP limits in middleware, per-host limit, concurrency cap and short cache inside
// sitecheck). Only the host the visitor typed is used, the request is always GET /, and nothing from the response body is returned.
func (h *handlers) siteCheck(c *echo.Context) error {
	if h.sitecheck == nil {
		return &APIError{Status: http.StatusServiceUnavailable, Code: "TOOL_UNAVAILABLE", Message: "The website checker is not available right now."}
	}
	var in struct {
		Host string `json:"host"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	ctx := c.Request().Context()
	start := time.Now()
	report, err := h.sitecheck.Inspect(ctx, in.Host)
	if err != nil {
		return h.toolFailed(c, "site check", in.Host, start, err)
	}
	h.log.InfoContext(ctx, "site check", "outcome", report.Verdict+"/"+report.Reason, "duration_ms", time.Since(start).Milliseconds())
	return c.JSON(http.StatusOK, report)
}

// dnsLookup is the free DNS lookup tool: anyone may ask for the public DNS records of a domain. The same protections as the other tools apply
// (POST with CSRF, per-IP limits in middleware, per-name limit, concurrency cap and short cache inside dnslookup). The records come from
// public resolvers over DNS-over-HTTPS, never from this server's own resolver, and nothing connects to the addresses they name.
func (h *handlers) dnsLookup(c *echo.Context) error {
	if h.dnslookup == nil {
		return &APIError{Status: http.StatusServiceUnavailable, Code: "TOOL_UNAVAILABLE", Message: "The DNS lookup is not available right now."}
	}
	var in struct {
		Host string `json:"host"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	ctx := c.Request().Context()
	start := time.Now()
	report, err := h.dnslookup.Inspect(ctx, in.Host)
	if err != nil {
		return h.toolFailed(c, "dns lookup", in.Host, start, err)
	}
	h.log.InfoContext(ctx, "dns lookup", "outcome", "ok", "duration_ms", time.Since(start).Milliseconds())
	return c.JSON(http.StatusOK, report)
}

// domainCheck is the free domain expiry checker: anyone may ask a registry, over RDAP (or WHOIS for the expiry date), when a domain expires and
// who it is registered with. The same protections as the other tools apply, plus a budget per registry inside domaincheck, because customers'
// expiry warnings use the same registries from the same server. Contact details are never returned.
func (h *handlers) domainCheck(c *echo.Context) error {
	if h.domaincheck == nil {
		return &APIError{Status: http.StatusServiceUnavailable, Code: "TOOL_UNAVAILABLE", Message: "The domain expiry checker is not available right now."}
	}
	var in struct {
		Host string `json:"host"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	ctx := c.Request().Context()
	start := time.Now()
	report, err := h.domaincheck.Inspect(ctx, in.Host)
	if err != nil {
		return h.toolFailed(c, "domain check", in.Host, start, err)
	}
	h.log.InfoContext(ctx, "domain check", "outcome", report.Status+"/"+report.Source, "duration_ms", time.Since(start).Milliseconds())
	return c.JSON(http.StatusOK, report)
}

// headerCheck is the free security headers checker: anyone may ask which security headers a public site's home page sends. The same protections
// as siteCheck apply (POST with CSRF, per-IP limits in middleware, per-host limit, concurrency cap and short cache inside headercheck). Only
// the host is used and the request is always GET /; the body is never read, and cookie values are never returned.
func (h *handlers) headerCheck(c *echo.Context) error {
	if h.headercheck == nil {
		return &APIError{Status: http.StatusServiceUnavailable, Code: "TOOL_UNAVAILABLE", Message: "The security headers checker is not available right now."}
	}
	var in struct {
		Host string `json:"host"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	ctx := c.Request().Context()
	start := time.Now()
	report, err := h.headercheck.Inspect(ctx, in.Host)
	if err != nil {
		return h.toolFailed(c, "header check", in.Host, start, err)
	}
	h.log.InfoContext(ctx, "header check", "outcome", report.Grade, "duration_ms", time.Since(start).Milliseconds())
	return c.JSON(http.StatusOK, report)
}

// emailCheck is the email part of the free website security report: anyone may ask whether a domain's SPF and DMARC records stop others from
// sending email in its name. The same protections as the DNS lookup apply, and the records come from the same public resolvers: nothing
// connects to the domain asked about.
func (h *handlers) emailCheck(c *echo.Context) error {
	if h.emailcheck == nil {
		return &APIError{Status: http.StatusServiceUnavailable, Code: "TOOL_UNAVAILABLE", Message: "The email check is not available right now."}
	}
	var in struct {
		Host string `json:"host"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	ctx := c.Request().Context()
	start := time.Now()
	report, err := h.emailcheck.Inspect(ctx, in.Host)
	if err != nil {
		return h.toolFailed(c, "email check", in.Host, start, err)
	}
	h.log.InfoContext(ctx, "email check", "outcome", "ok", "duration_ms", time.Since(start).Milliseconds())
	return c.JSON(http.StatusOK, report)
}
