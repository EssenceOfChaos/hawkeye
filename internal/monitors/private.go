package monitors

import (
	"context"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hawkeye/internal/plans"
	"hawkeye/internal/results"
	"hawkeye/internal/safehttp"
	"hawkeye/internal/validation"
)

// Monitors on private locations (docs/plan-private-locations.md, "One kind of location per monitor" and the validation decision of
// 2026-12-17). A monitor runs either from HawkEye's regions or from one or more of the organization's private locations, never both. One that
// runs only from private locations may check what only the customer's network can reach: private addresses, internal host names (a single label
// such as `intranet` included) and any port. Cloud metadata and other never-reachable addresses are refused here as early feedback; the agent
// refuses them whatever the server says. Monitors on HawkEye's regions keep the public rules, so moving one there checks its target again.

// MaxPrivateLocationsPerMonitor is the most private locations one monitor may list: as many as any account can have. A monitor can run from every
// location its organization's plan includes, and from none beyond it.
const MaxPrivateLocationsPerMonitor = plans.MaxOwnPrivateLocations

// privateKinds are the monitor kinds agents run. Heartbeats are pinged by the customer's job and run from nowhere.
var privateKinds = []string{TypeHTTP, TypeWorkflow, TypeTCP, TypeDNS}

// privateHint is added to a public-rule refusal when the target would be accepted from a private location.
const privateHint = ". HawkEye's regions can only reach public addresses: to check something inside your network, run this monitor from one of your private locations"

var (
	hostLabelRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	dnsLabelRE  = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?$`)
)

const neverReachableReason = "is a cloud metadata, link-local or reserved address, which private location agents never contact"

// privateHost checks the host of a monitor on private locations: any address except the never-reachable ones, or a host name that may be
// internal (a single label, or a name under .local, .internal, .lan and the like). dns allows the underscores of service names.
func privateHost(host string, dns bool) (string, string) {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if host == "" {
		return "", "must include a host name"
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" {
			return "", "must be an address without a zone"
		}
		if safehttp.NeverReachable(ip) {
			return "", neverReachableReason
		}
		return ip.Unmap().String(), ""
	}
	if len(host) > 253 {
		return "", "is too long to be a host name"
	}
	label := hostLabelRE
	if dns {
		label = dnsLabelRE
	}
	for _, l := range strings.Split(host, ".") {
		if !label.MatchString(l) {
			return "", "must be a valid host name or IP address"
		}
	}
	return host, ""
}

// normalizePrivateURL is NormalizeURL for a monitor on private locations: http or https, no credentials, any port, and a host privateHost
// accepts.
func normalizePrivateURL(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxURLLen {
		return "", "must be a URL of at most 2048 characters"
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", "must be a valid URL"
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", "must start with http:// or https://"
	}
	if u.User != nil {
		return "", "must not contain credentials"
	}
	if u.Hostname() == "" || u.Opaque != "" {
		return "", "must include a host name"
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.Atoi(p); err != nil || n < 1 || n > 65535 {
			return "", "the port must be between 1 and 65535"
		}
	}
	if _, reason := privateHost(u.Hostname(), false); reason != "" {
		return "", reason
	}
	u.Scheme = scheme
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	return u.String(), ""
}

// normalizeTarget checks a website or API address by the rules of where the monitor runs.
func normalizeTarget(raw string, private bool) (string, string) {
	if private {
		return normalizePrivateURL(raw)
	}
	u, reason := NormalizeURL(raw)
	if reason != "" {
		if _, r := normalizePrivateURL(raw); r == "" {
			reason += privateHint
		}
	}
	return u, reason
}

// privateDNSName is the host name a DNS monitor on private locations looks up: one privateHost accepts, but a name, not an address.
func privateDNSName(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if i := strings.Index(raw, "://"); i >= 0 {
		if u, err := url.Parse(raw); err == nil {
			raw = u.Hostname()
		}
	}
	if _, err := netip.ParseAddr(raw); err == nil {
		return "", "must be a host name, not an IP address"
	}
	return privateHost(raw, true)
}

// isPrivate reports whether the monitor runs from private locations.
func (f *fields) isPrivate() bool { return len(f.private) > 0 }

// validatePrivate checks the choice of location that needs no database: the kind, and that the monitor doesn't also choose regions.
func (f *fields) validatePrivate(bad map[string]string) {
	if !f.isPrivate() {
		return
	}
	if !slices.Contains(privateKinds, f.kind) {
		bad["private_location_ids"] = "can't be used by heartbeat monitors: your job pings HawkEye, so they don't run from a location"
	}
	if len(f.regions) > 0 {
		bad["regions"] = "a monitor runs from HawkEye's regions or from private locations, not both: leave regions empty to use private locations"
	}
	if len(f.private) > MaxPrivateLocationsPerMonitor {
		bad["private_location_ids"] = fmt.Sprintf("at most %d private locations per monitor", MaxPrivateLocationsPerMonitor)
	}
}

// cleanPrivateLocations checks a monitor's private locations against the database: each is one of the organization's, not deleted and
// within the plan. It returns them without repeats, in the order given.
func (s *Service) cleanPrivateLocations(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	out := []uuid.UUID{}
	for _, id := range ids {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		return out, nil
	}
	most, err := s.plans.CanUsePrivateLocations(ctx, tx, orgID)
	if err != nil {
		return nil, err
	}
	if len(out) > most {
		return nil, validation.New("private_location_ids", fmt.Sprintf("at most %d private locations per monitor, as many as your plan includes", most))
	}
	rows, err := tx.Query(ctx, `SELECT id, name, over_plan FROM private_locations
		WHERE organization_id = $1 AND deleted_at IS NULL AND id = ANY($2)`, orgID, out)
	if err != nil {
		return nil, err
	}
	type loc struct {
		name string
		over bool
	}
	found := map[uuid.UUID]loc{}
	for rows.Next() {
		var id uuid.UUID
		var l loc
		if err := rows.Scan(&id, &l.name, &l.over); err != nil {
			rows.Close()
			return nil, err
		}
		found[id] = l
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range out {
		l, ok := found[id]
		switch {
		case !ok:
			return nil, validation.New("private_location_ids", fmt.Sprintf("%s is not one of your private locations", id))
		case l.over:
			return nil, validation.New("private_location_ids", fmt.Sprintf("%q is beyond the number of private locations your plan includes: upgrade, or delete another location", l.name))
		}
	}
	return out, nil
}

// savePrivateLocations stores where a monitor runs. Leaving private locations clears the "location offline" state at once; entering them
// leaves it to the sweeper (internal/privatelocations), which sets it within seconds if none of the locations is online.
func savePrivateLocations(ctx context.Context, tx pgx.Tx, id uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, bool, error) {
	var out []uuid.UUID
	var offline bool
	err := tx.QueryRow(ctx, `UPDATE monitors SET private_location_ids = $2, locations_offline = locations_offline AND cardinality($2::uuid[]) > 0
		WHERE id = $1 RETURNING private_location_ids, locations_offline`, id, ids).Scan(&out, &offline)
	return out, offline, err
}

// privateStatuses is RegionStatuses for a monitor on private locations: its live locations in the order chosen, by name.
func (s *Service) privateStatuses(ctx context.Context, m Monitor, known map[string]RegionStatus) ([]RegionStatus, error) {
	rows, err := s.pool.Query(ctx, `SELECT l.id, l.name, NOT (`+results.LocationOnlineSQL+`), l.update_needed_since IS NOT NULL FROM private_locations l
		WHERE l.organization_id = $1 AND l.deleted_at IS NULL AND l.id = ANY($2)`, m.OrganizationID, m.PrivateLocationIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type loc struct {
		name                           string
		offline, waiting, updateNeeded bool
	}
	locs := map[uuid.UUID]loc{}
	for rows.Next() {
		var id uuid.UUID
		var l loc
		var offline *bool // NULL: the agent never called in
		if err := rows.Scan(&id, &l.name, &offline, &l.updateNeeded); err != nil {
			return nil, err
		}
		l.waiting = offline == nil
		l.offline = offline != nil && *offline
		locs[id] = l
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []RegionStatus{}
	for _, id := range m.PrivateLocationIDs {
		l, ok := locs[id]
		if !ok {
			continue
		}
		code := results.PrivateRegionPrefix + id.String()
		r, seen := known[code]
		if !seen {
			r = RegionStatus{Region: code, Status: "unknown"}
		}
		r.Name, r.Private, r.Offline, r.Waiting, r.UpdateNeeded = l.name, true, l.offline, l.waiting, l.updateNeeded
		out = append(out, r)
	}
	return out, nil
}
