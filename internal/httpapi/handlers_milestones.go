package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"hawkeye/internal/milestones"
)

// nextMilestone returns the milestone the signed-in person should be invited to share in this organization, or null (docs/plan-share-milestones.md).
func (h *handlers) nextMilestone(c *echo.Context) error {
	m, err := h.milestones.Next(c.Request().Context(), currentUser(c).ID, currentOrg(c), time.Now())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"milestone": m})
}

// viewMilestone records that the person was shown a milestone's card, and what they did: {"action": "shared_x" | "shared_telegram" | "dismissed"},
// or no action when it was only shown.
func (h *handlers) viewMilestone(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("milestoneID"))
	if err != nil {
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Milestone not found."}
	}
	var in struct {
		Action string `json:"action"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	switch err := h.milestones.View(c.Request().Context(), currentUser(c).ID, currentOrg(c), id, in.Action); {
	case errors.Is(err, milestones.ErrNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Milestone not found."}
	case errors.Is(err, milestones.ErrInvalidAction):
		return &APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "One or more fields are invalid.",
			Details: map[string]any{"fields": map[string]string{"action": "must be shared_x, shared_telegram or dismissed"}}}
	case err != nil:
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// sharePrompts says whether the signed-in person is shown the milestone share cards (on by default).
func (h *handlers) sharePrompts(c *echo.Context) error {
	on, err := h.milestones.Enabled(c.Request().Context(), currentUser(c).ID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"share_prompts": on})
}

// putSharePrompts turns the milestone share cards on or off for the signed-in person: {"share_prompts": bool}.
func (h *handlers) putSharePrompts(c *echo.Context) error {
	var in struct {
		On *bool `json:"share_prompts"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	if in.On == nil {
		return &APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "One or more fields are invalid.",
			Details: map[string]any{"fields": map[string]string{"share_prompts": "is required"}}}
	}
	if err := h.milestones.SetEnabled(c.Request().Context(), currentUser(c).ID, *in.On); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"share_prompts": *in.On})
}
