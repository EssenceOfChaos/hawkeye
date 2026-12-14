package uptimerobot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"sort"
	"strings"
)

// Fetch reads the whole account: about six requests, plus one per 200 monitors. Maintenance windows answer 403 (code 003-008) on UptimeRobot's
// Free plan; that means none, not an error.
func (c *Client) Fetch(ctx context.Context) (*Account, error) {
	a := &Account{}
	if err := c.get(ctx, "/user/me", &a.User); err != nil {
		return nil, err
	}
	raw, err := pages[json.RawMessage](ctx, c, "/monitors?limit=200")
	if err != nil {
		return nil, err
	}
	a.Monitors, a.Unreadable = decodeMonitors(raw)
	if a.Contacts, err = pages[Contact](ctx, c, "/alert-contacts"); err != nil {
		return nil, err
	}
	if a.Integrations, err = pages[Integration](ctx, c, "/integrations"); err != nil {
		return nil, err
	}
	a.Maintenance, err = pages[MaintenanceWindow](ctx, c, "/maintenance-windows")
	if apiErr := (*APIError)(nil); errors.As(err, &apiErr) && apiErr.Status == http.StatusForbidden && apiErr.Code == "003-008" {
		a.Maintenance, err = nil, nil
	}
	if err != nil {
		return nil, err
	}
	if a.StatusPages, err = pages[StatusPage](ctx, c, "/psps"); err != nil {
		return nil, err
	}
	if a.Groups, err = pages[Group](ctx, c, "/monitor-groups"); err != nil {
		return nil, err
	}
	if a.Tags, err = pages[Tag](ctx, c, "/tags"); err != nil {
		return nil, err
	}
	return a, nil
}

// pages reads a list and every page after it: lists give a full nextLink, /tags a nextCursorId. A next link is followed only when it is on the
// base's scheme, host and path, so the key is never sent anywhere else.
func pages[T any](ctx context.Context, c *Client, first string) ([]T, error) {
	var out []T
	next := first
	for seen := 0; next != ""; seen++ {
		if seen == 1000 {
			return nil, errors.New("uptimerobot: too many pages")
		}
		var page struct {
			Data         []T     `json:"data"`
			NextLink     *string `json:"nextLink"`
			NextCursorID *any    `json:"nextCursorId"`
		}
		if err := c.get(ctx, next, &page); err != nil {
			return nil, err
		}
		out = append(out, page.Data...)
		switch {
		case page.NextLink != nil && *page.NextLink != "":
			if !c.ours(*page.NextLink) {
				return nil, ErrForeignLink
			}
			next = *page.NextLink
		case page.NextCursorID != nil && *page.NextCursorID != nil:
			cursor, _ := json.Marshal(*page.NextCursorID)
			path, _, _ := strings.Cut(first, "?")
			next = path + "?cursor=" + url.QueryEscape(strings.Trim(string(cursor), `"`))
		default:
			next = ""
		}
	}
	return out, nil
}

// ours reports whether link is on the API itself: the base's scheme and host, under its path.
func (c *Client) ours(link string) bool {
	b, err1 := url.Parse(c.base)
	u, err2 := url.Parse(link)
	return err1 == nil && err2 == nil && u.Scheme == b.Scheme && u.Host == b.Host && u.User == nil &&
		(u.Path == b.Path || strings.HasPrefix(u.Path, b.Path+"/"))
}

// decodeMonitors decodes the monitors and logs, once and by name only, the fields this code doesn't know, so the first account with a type
// we've only seen in the spec shows where the spec was wrong. Values are never logged: they can be passwords.
func decodeMonitors(raw []json.RawMessage) (ms []Monitor, unreadable []string) {
	known := knownFields()
	unknown := map[string]bool{}
	out := make([]Monitor, 0, len(raw))
	for _, r := range raw {
		var m Monitor
		if err := json.Unmarshal(r, &m); err != nil {
			unreadable = append(unreadable, unreadableName(r))
			continue
		}
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(r, &fields)
		for k := range fields {
			if !known[k] {
				unknown[k] = true
			}
		}
		out = append(out, m)
	}
	if len(unknown) > 0 {
		names := make([]string, 0, len(unknown))
		for k := range unknown {
			names = append(names, k)
		}
		sort.Strings(names)
		slog.Info("uptimerobot: unknown monitor fields", "fields", names)
	}
	if len(unreadable) > 0 {
		slog.Info("uptimerobot: monitors left out, their fields had unexpected types", "count", len(unreadable))
	}
	return out, unreadable
}

// unreadableName names a monitor that couldn't be read, as far as its name or id can be.
func unreadableName(r json.RawMessage) string {
	var loose struct {
		ID           any `json:"id"`
		FriendlyName any `json:"friendlyName"`
	}
	_ = json.Unmarshal(r, &loose)
	if n, ok := loose.FriendlyName.(string); ok && strings.TrimSpace(n) != "" {
		return strings.TrimSpace(n)
	}
	if loose.ID != nil {
		return fmt.Sprintf("monitor %v", loose.ID)
	}
	return "a monitor"
}

func knownFields() map[string]bool {
	known := map[string]bool{}
	t := reflect.TypeOf(Monitor{})
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		known[name] = true
	}
	for _, f := range ignoredMonitorFields {
		known[f] = true
	}
	return known
}
