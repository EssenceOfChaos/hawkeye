package checkly

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

const (
	pageSize = 100 // the most Checkly gives
	maxPages = 100
)

// Accounts lists the accounts the key can see. Everything else is read from one of them.
func (c *Client) Accounts(ctx context.Context) ([]AccountRef, error) {
	var out []AccountRef
	if err := c.get(ctx, "", "/v1/accounts", &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Fetch reads one account: seven requests, plus one per 100 of anything. Only the checks are required: a list the key may not read is named in
// Refused, and something whose fields aren't what we expect is named in Unreadable.
func (c *Client) Fetch(ctx context.Context, accountID string) (*Account, error) {
	a := &Account{}
	// First, because a key that can read these is good: whatever answer it gets for another list is about that list.
	raw, err := c.pages(ctx, accountID, "/v1/checks?applyGroupSettings=true&")
	if err != nil {
		return nil, err
	}
	a.Checks = decode[Check](a, raw, "a check")
	if err := c.plan(ctx, accountID, a); err != nil {
		return nil, err
	}
	for _, l := range []struct {
		name, path string
		keep       func([]json.RawMessage)
	}{
		{ListGroups, "/v1/check-groups?", func(r []json.RawMessage) { a.Groups = decode[Group](a, r, "a check group") }},
		{ListVariables, "/v1/variables?", func(r []json.RawMessage) { a.Variables = decode[Variable](a, r, "a variable") }},
		{ListChannels, "/v1/alert-channels?", func(r []json.RawMessage) { a.Channels = decode[Channel](a, r, "an alert channel") }},
		{ListMaintenance, "/v1/maintenance-windows?", func(r []json.RawMessage) {
			a.Maintenance = decode[MaintenanceWindow](a, r, "a maintenance window")
		}},
	} {
		raw, err := c.pages(ctx, accountID, l.path)
		if a.refused(l.name, err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		l.keep(raw)
	}
	raw, err = c.statusPages(ctx, accountID)
	if !a.refused(ListStatusPages, err) {
		if err != nil {
			return nil, err
		}
		a.StatusPages = decode[StatusPage](a, raw, "a status page")
	}
	return a, nil
}

// refused notes a list the key may not read, or that the account's plan doesn't include, and reports whether err was that.
func (a *Account) refused(list string, err error) bool {
	var apiErr *APIError
	switch {
	case errors.Is(err, ErrKeyInvalid): // a 401
	case errors.As(err, &apiErr) && slices.Contains([]int{http.StatusForbidden, http.StatusPaymentRequired, http.StatusNotFound}, apiErr.Status):
	default:
		return false
	}
	a.Refused = append(a.Refused, list)
	return true
}

// plan reads the plan and add-ons, used only to compare prices: a shape we don't know counts as not read, never as "no add-ons".
func (c *Client) plan(ctx context.Context, accountID string, a *Account) error {
	var raw json.RawMessage
	if err := c.get(ctx, accountID, "/v1/accounts/me", &raw); a.refused(ListPlan, err) {
		return nil
	} else if err != nil {
		return err
	}
	var me struct {
		Plan   string `json:"plan"`
		Addons map[string]struct {
			Tier string `json:"tier"`
		} `json:"addons"`
	}
	if json.Unmarshal(raw, &me) != nil {
		a.Refused = append(a.Refused, ListPlan)
		return nil
	}
	a.Plan, a.Addons = me.Plan, map[string]string{}
	for name, addon := range me.Addons {
		a.Addons[name] = addon.Tier
	}
	return nil
}

// pages reads every page of a list. path ends with "?" or "&". The last page is the first one that isn't full.
func (c *Client) pages(ctx context.Context, accountID, path string) ([]json.RawMessage, error) {
	var out []json.RawMessage
	for page := 1; page <= maxPages; page++ {
		var got []json.RawMessage
		if err := c.get(ctx, accountID, fmt.Sprintf("%slimit=%d&page=%d", path, pageSize, page), &got); err != nil {
			return nil, err
		}
		out = append(out, got...)
		if len(got) < pageSize {
			return out, nil
		}
	}
	return nil, errTooManyPages
}

// statusPages reads the one list that pages with a cursor.
func (c *Client) statusPages(ctx context.Context, accountID string) ([]json.RawMessage, error) {
	var out []json.RawMessage
	next := ""
	for range maxPages {
		var got struct {
			Entries []json.RawMessage `json:"entries"`
			NextID  *string           `json:"nextId"`
		}
		path := fmt.Sprintf("/v1/status-pages?limit=%d", pageSize)
		if next != "" {
			path += "&nextId=" + url.QueryEscape(next)
		}
		if err := c.get(ctx, accountID, path, &got); err != nil {
			return nil, err
		}
		out = append(out, got.Entries...)
		if got.NextID == nil || *got.NextID == "" {
			return out, nil
		}
		next = *got.NextID
	}
	return nil, errTooManyPages
}

// nul finds an escaped NUL in JSON, and not an escaped backslash before "u0000". PostgreSQL can't store one, so it would fail the whole import.
var nul = regexp.MustCompile(`(^|[^\\])(\\\\)*\\u0000`)

// decode reads each item on its own, so one with a field of an unexpected type is left out and named, and the rest still import. Only counts
// are logged: a value can be a password.
func decode[T any](a *Account, raw []json.RawMessage, what string) []T {
	out := make([]T, 0, len(raw))
	bad := 0
	for _, r := range raw {
		var v T
		if nul.Match(r) || json.Unmarshal(r, &v) != nil {
			bad++
			a.Unreadable = append(a.Unreadable, itemName(r, what))
			continue
		}
		out = append(out, v)
	}
	if bad > 0 {
		slog.Info("checkly: left out, their fields couldn't be used", "what", what, "count", bad)
	}
	return out
}

// itemName names something that couldn't be read, as far as its name can be.
func itemName(r json.RawMessage, what string) string {
	var loose struct {
		Name any `json:"name"`
	}
	_ = json.Unmarshal(r, &loose)
	if n, ok := loose.Name.(string); ok {
		if n = strings.TrimSpace(strings.ReplaceAll(n, "\x00", "")); n != "" {
			return n
		}
	}
	return what
}
