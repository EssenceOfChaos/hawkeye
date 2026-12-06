package httpapi

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"hawkeye/internal/audit"
	"hawkeye/internal/clientlinks"
	"hawkeye/internal/plans"
)

// Client view-only links (docs/plan-client-links.md). Anyone in the organization can list them; only the owner makes, changes, replaces or
// revokes them. The address is in the response only when it is made or replaced: HawkEye keeps just a hash of it.

func clientLinkID(c *echo.Context) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Param("linkID"))
	if err != nil {
		return uuid.Nil, mapError(clientlinks.ErrNotFound)
	}
	return id, nil
}

func clientLinkTarget(l clientlinks.Link) target { return target{"client_link", l.ID.String(), l.Name} }

// clientLinkURL is the address a client opens. The token is in the fragment, which browsers never send to any server: not in requests, referrers,
// access logs or analytics.
func (h *handlers) clientLinkURL(token string) string { return h.appBaseURL + "/client#" + token }

// listClientLinks returns the organization's links and how many its plan includes.
func (h *handlers) listClientLinks(c *echo.Context) error {
	ctx := c.Request().Context()
	links, err := h.clientLinks.List(ctx, currentOrg(c))
	if err != nil {
		return err
	}
	p, err := plans.EffectivePlan(ctx, h.db, currentOrg(c))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"client_links": links, "limit": p.MaxClientLinks})
}

func (h *handlers) getClientLink(c *echo.Context) error {
	id, err := clientLinkID(c)
	if err != nil {
		return err
	}
	l, err := h.clientLinks.Get(c.Request().Context(), currentOrg(c), id)
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, map[string]any{"client_link": l})
}

func (h *handlers) createClientLink(c *echo.Context) error {
	var in clientlinks.Input
	if err := bind(c, &in); err != nil {
		return err
	}
	l, token, err := h.clientLinks.Create(c.Request().Context(), currentOrg(c), currentUser(c).ID, in)
	if err != nil {
		return mapError(err)
	}
	h.recordOrg(c, audit.ClientLinkCreated, clientLinkTarget(l), map[string]any{"tag": l.TagName})
	c.Response().Header().Set("Cache-Control", "no-store") // the address is shown this once
	return c.JSON(http.StatusCreated, map[string]any{"client_link": l, "url": h.clientLinkURL(token)})
}

func (h *handlers) updateClientLink(c *echo.Context) error {
	id, err := clientLinkID(c)
	if err != nil {
		return err
	}
	var in clientlinks.Update
	if err := bind(c, &in); err != nil {
		return err
	}
	l, err := h.clientLinks.Edit(c.Request().Context(), currentOrg(c), id, in)
	if err != nil {
		return mapError(err)
	}
	h.recordOrg(c, audit.ClientLinkChanged, clientLinkTarget(l), map[string]any{"tag": l.TagName, "show_causes": l.ShowCauses,
		"show_reports": l.ShowReports, "expires_at": l.ExpiresAt})
	return c.JSON(http.StatusOK, map[string]any{"client_link": l})
}

func (h *handlers) replaceClientLink(c *echo.Context) error {
	id, err := clientLinkID(c)
	if err != nil {
		return err
	}
	l, token, err := h.clientLinks.Replace(c.Request().Context(), currentOrg(c), id)
	if err != nil {
		return mapError(err)
	}
	h.recordOrg(c, audit.ClientLinkReplaced, clientLinkTarget(l), nil)
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, map[string]any{"client_link": l, "url": h.clientLinkURL(token)})
}

func (h *handlers) revokeClientLink(c *echo.Context) error {
	id, err := clientLinkID(c)
	if err != nil {
		return err
	}
	l, err := h.clientLinks.Revoke(c.Request().Context(), currentOrg(c), id)
	if err != nil {
		return mapError(err)
	}
	h.recordOrg(c, audit.ClientLinkRevoked, clientLinkTarget(l), map[string]any{"tag": l.TagName})
	return c.NoContent(http.StatusNoContent)
}
