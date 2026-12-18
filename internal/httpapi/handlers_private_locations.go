package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"hawkeye/internal/audit"
	"hawkeye/internal/monitors"
	"hawkeye/internal/privatelocations"
)

// Private locations (docs/plan-private-locations.md, "App"). Any member, and API keys, may list them: the monitor form and scripts need their
// names and IDs. Everything else is the owner's and needs a session, because creating a location or a key shows an agent key, which is never
// readable afterward, through the API or otherwise.

var errLocationsOff = &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Not found."}

func locationError(err error) error {
	switch {
	case errors.Is(err, privatelocations.ErrNotFound):
		return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "That private location (or key) doesn't exist."}
	case errors.Is(err, privatelocations.ErrTooManyKeys):
		return &APIError{Status: http.StatusConflict, Code: "TOO_MANY_KEYS", Message: "This location already has two keys. Revoke one before creating another."}
	}
	return mapError(err)
}

func (h *handlers) locationID(c *echo.Context) (uuid.UUID, error) {
	if h.privateLocations == nil {
		return uuid.Nil, errLocationsOff
	}
	id, err := uuid.Parse(c.Param("locationID"))
	if err != nil {
		return uuid.Nil, locationError(privatelocations.ErrNotFound)
	}
	return id, nil
}

func (h *handlers) listPrivateLocations(c *echo.Context) error {
	if h.privateLocations == nil {
		return errLocationsOff
	}
	ctx := c.Request().Context()
	locs, err := h.privateLocations.List(ctx, currentOrg(c))
	if err != nil {
		return err
	}
	p, err := h.plans.Plan(ctx, h.pool, currentOrg(c))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"locations": locs, "max_locations": p.MaxPrivateLocations,
		"max_per_monitor": monitors.MaxPrivateLocationsPerMonitor})
}

func (h *handlers) createPrivateLocation(c *echo.Context) error {
	if h.privateLocations == nil {
		return errLocationsOff
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	loc, key, err := h.privateLocations.Create(c.Request().Context(), currentOrg(c), currentUser(c).ID, in.Name)
	if err != nil {
		return locationError(err)
	}
	h.recordOrg(c, audit.PrivateLocationCreated, target{"private_location", loc.ID.String(), loc.Name}, nil)
	loc.Monitors = []privatelocations.MonitorRef{}
	// The key is in this response only; HawkEye keeps just its hash.
	return c.JSON(http.StatusCreated, map[string]any{"location": loc, "key": key})
}

func (h *handlers) renamePrivateLocation(c *echo.Context) error {
	id, err := h.locationID(c)
	if err != nil {
		return err
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	from := h.nameOf(c, `SELECT name FROM private_locations WHERE id = $1 AND organization_id = $2 AND deleted_at IS NULL`, id)
	name, err := h.privateLocations.Rename(c.Request().Context(), currentOrg(c), id, in.Name)
	if err != nil {
		return locationError(err)
	}
	if name != from {
		h.recordOrg(c, audit.PrivateLocationRenamed, target{"private_location", id.String(), name}, map[string]any{"from": from, "to": name})
	}
	return c.JSON(http.StatusOK, map[string]any{"id": id, "name": name})
}

func (h *handlers) deletePrivateLocation(c *echo.Context) error {
	id, err := h.locationID(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	name := h.nameOf(c, `SELECT name FROM private_locations WHERE id = $1 AND organization_id = $2 AND deleted_at IS NULL`, id)
	err = h.privateLocations.Delete(ctx, currentOrg(c), id)
	if errors.Is(err, privatelocations.ErrInUse) {
		using, uerr := h.privateLocations.MonitorsUsing(ctx, currentOrg(c), id)
		if uerr != nil {
			return uerr
		}
		return &APIError{Status: http.StatusConflict, Code: "LOCATION_IN_USE",
			Message: "Monitors still run from this location. Move them to another location, or delete them, first.",
			Details: map[string]any{"monitors": using}}
	}
	if err != nil {
		return locationError(err)
	}
	h.recordOrg(c, audit.PrivateLocationDeleted, target{"private_location", id.String(), name}, nil)
	return c.NoContent(http.StatusNoContent)
}

func (h *handlers) listAgentKeys(c *echo.Context) error {
	id, err := h.locationID(c)
	if err != nil {
		return err
	}
	keys, err := h.privateLocations.Keys(c.Request().Context(), currentOrg(c), id)
	if err != nil {
		return locationError(err)
	}
	return c.JSON(http.StatusOK, map[string]any{"keys": keys, "max_keys": privatelocations.MaxLiveKeys})
}

type agentKeyInput struct {
	ExpiresAt *time.Time `json:"expires_at"` // null or left out: the key never expires (the default)
}

func (h *handlers) createAgentKey(c *echo.Context) error {
	id, err := h.locationID(c)
	if err != nil {
		return err
	}
	var in agentKeyInput
	if err := bind(c, &in); err != nil {
		return err
	}
	k, key, err := h.privateLocations.CreateKey(c.Request().Context(), currentOrg(c), id, currentUser(c).ID, in.ExpiresAt)
	if err != nil {
		return locationError(err)
	}
	name := h.nameOf(c, `SELECT name FROM private_locations WHERE id = $1 AND organization_id = $2`, id)
	h.recordOrg(c, audit.AgentKeyCreated, target{"private_location", id.String(), name}, map[string]any{"prefix": k.Prefix, "expires_at": k.ExpiresAt})
	// The key is in this response only.
	return c.JSON(http.StatusCreated, map[string]any{"key": k, "token": key})
}

func (h *handlers) setAgentKeyExpiry(c *echo.Context) error {
	id, err := h.locationID(c)
	if err != nil {
		return err
	}
	keyID, err := uuid.Parse(c.Param("keyID"))
	if err != nil {
		return locationError(privatelocations.ErrNotFound)
	}
	var in agentKeyInput
	if err := bind(c, &in); err != nil {
		return err
	}
	k, err := h.privateLocations.SetKeyExpiry(c.Request().Context(), currentOrg(c), id, keyID, in.ExpiresAt)
	if err != nil {
		return locationError(err)
	}
	name := h.nameOf(c, `SELECT name FROM private_locations WHERE id = $1 AND organization_id = $2`, id)
	h.recordOrg(c, audit.AgentKeyExpiryChanged, target{"private_location", id.String(), name}, map[string]any{"prefix": k.Prefix, "expires_at": k.ExpiresAt})
	return c.JSON(http.StatusOK, map[string]any{"key": k})
}

func (h *handlers) revokeAgentKey(c *echo.Context) error {
	id, err := h.locationID(c)
	if err != nil {
		return err
	}
	keyID, err := uuid.Parse(c.Param("keyID"))
	if err != nil {
		return locationError(privatelocations.ErrNotFound)
	}
	var prefix string
	_ = h.db.QueryRow(c.Request().Context(), `SELECT k.prefix FROM private_location_keys k JOIN private_locations l ON l.id = k.location_id
		WHERE k.id = $1 AND l.id = $2 AND l.organization_id = $3`, keyID, id, currentOrg(c)).Scan(&prefix)
	if err := h.privateLocations.RevokeKey(c.Request().Context(), currentOrg(c), id, keyID); err != nil {
		return locationError(err)
	}
	name := h.nameOf(c, `SELECT name FROM private_locations WHERE id = $1 AND organization_id = $2`, id)
	h.recordOrg(c, audit.AgentKeyRevoked, target{"private_location", id.String(), name}, map[string]any{"prefix": prefix})
	return c.NoContent(http.StatusNoContent)
}
