package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"hawkeye/internal/audit"
	"hawkeye/internal/imports"
	"hawkeye/internal/imports/uptimerobot"
	"hawkeye/internal/organizations"
	"hawkeye/internal/plans"
)

// importPreviewsPerHour limits account reads per organization, so the endpoint can't be used to hammer UptimeRobot with someone else's key.
const importPreviewsPerHour = 10

// previewUptimeRobot reads an UptimeRobot account with a read-only key, maps it and stores the preview. The key is used for the reads and
// dropped: it is never stored, logged or put in an error.
func (h *handlers) previewUptimeRobot(c *echo.Context) error {
	var body struct {
		Key string `json:"key"`
	}
	if err := bind(c, &body); err != nil {
		return err
	}
	if body.Key == "" {
		return fieldError("key", "is required")
	}
	ctx := c.Request().Context()
	org := currentOrg(c)
	h.imports.Started(uptimerobot.Source)
	client := h.uptimeRobot(body.Key)
	body.Key = ""
	account, err := readAccount(ctx, client)
	if err != nil {
		return h.importReadError(c, err)
	}

	usage, err := h.plans.Usage(ctx, h.pool, org)
	if err != nil {
		return err
	}
	onSale, err := plans.List(ctx, h.pool)
	if err != nil {
		return err
	}
	preview, secrets := uptimerobot.Map(account, uptimerobot.Target{Plan: usage.Plan, Plans: onSale, Now: time.Now()})
	if len(preview.Items) == 0 {
		return &APIError{Status: http.StatusUnprocessableEntity, Code: "NOTHING_TO_IMPORT", Message: "There is nothing to import in this UptimeRobot account."}
	}
	room, err := h.imports.Room(ctx, org, usage.Plan, usage.MonitorsUsed)
	if err != nil {
		return err
	}
	imports.Annotate(&preview, room)
	st, err := h.imports.Save(ctx, org, currentUser(c).ID, preview, secrets)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, st)
}

func readAccount(ctx context.Context, client *uptimerobot.Client) (*uptimerobot.Account, error) {
	if err := client.CheckReadOnly(ctx); err != nil {
		return nil, err
	}
	return client.Fetch(ctx)
}

// importReadError turns a failed account read into a message for the person. Only the error is logged: it never contains the key.
func (h *handlers) importReadError(c *echo.Context, err error) error {
	switch {
	case errors.Is(err, uptimerobot.ErrKeyInvalid):
		return fieldError("key", "UptimeRobot didn't accept this key.")
	case errors.Is(err, uptimerobot.ErrKeyCanWrite):
		return fieldError("key", "This key can make changes. Use the read-only API key from UptimeRobot's Integrations & API page.")
	case errors.Is(err, uptimerobot.ErrRateLimited), errors.Is(err, context.DeadlineExceeded):
		return &APIError{Status: http.StatusServiceUnavailable, Code: "UNAVAILABLE", Message: "UptimeRobot is busy; try again in a minute."}
	}
	h.log.WarnContext(c.Request().Context(), "uptimerobot: reading the account failed", "error", err)
	return &APIError{Status: http.StatusBadGateway, Code: "UPSTREAM_ERROR", Message: "UptimeRobot couldn't be read; try again."}
}

func (h *handlers) getImport(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("importID"))
	if err != nil {
		return importNotFound
	}
	st, err := h.imports.Get(c.Request().Context(), currentOrg(c), id)
	if err != nil {
		return importError(err, imports.SourceInfo{})
	}
	return c.JSON(http.StatusOK, st)
}

func (h *handlers) applyImport(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("importID"))
	if err != nil {
		return importNotFound
	}
	var in imports.ApplyInput
	if err := bind(c, &in); err != nil {
		return err
	}
	u := currentUser(c)
	actor := imports.Actor{ID: u.ID, Email: u.Email, Owner: c.Get(roleKey) == organizations.RoleOwner}
	st, err := h.imports.Get(c.Request().Context(), currentOrg(c), id)
	if err != nil {
		return importError(err, imports.SourceInfo{})
	}
	src, _ := imports.SourceByID(st.Source)
	res, err := h.imports.Apply(c.Request().Context(), currentOrg(c), actor, id, in)
	if err != nil {
		return importError(err, src)
	}
	// Apply finishes even when the request is gone (the tab closed, or it ran past the request timeout); so does its log entry.
	c.SetRequest(c.Request().WithContext(context.WithoutCancel(c.Request().Context())))
	h.recordOrg(c, audit.ImportApplied, target{"import", id.String(), st.Source}, map[string]any{"source": st.Source,
		"created": len(res.Created), "existing": len(res.Existing), "skipped": len(res.Skipped), "failed": len(res.Failed)})
	return c.JSON(http.StatusOK, res)
}

var importNotFound = &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Import not found."}

// importError words an import that can't be read or applied; src is the service it came from, once that is known.
func importError(err error, src imports.SourceInfo) error {
	switch {
	case errors.Is(err, imports.ErrNotFound):
		return importNotFound
	case errors.Is(err, imports.ErrApplied):
		return &APIError{Status: http.StatusConflict, Code: "ALREADY_APPLIED", Message: "This preview was already applied."}
	case errors.Is(err, imports.ErrSecretsUnreadable):
		return &APIError{Status: http.StatusConflict, Code: "READ_AGAIN",
			Message: imports.UnreadableText(src) + " Read your " + src.Name + " account again."}
	case errors.Is(err, imports.ErrExpired):
		return &APIError{Status: http.StatusGone, Code: "EXPIRED", Message: "This preview has expired. Read the account again."}
	}
	return mapError(err)
}

func fieldError(field, msg string) error {
	return &APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "One or more fields are invalid.",
		Details: map[string]any{"fields": map[string]string{field: msg}}}
}
