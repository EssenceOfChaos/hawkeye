// Package privatelocations keeps customers' private locations and their agent keys (docs/plan-private-locations.md). A private location is a
// place the customer runs HawkEye's agent, inside their own network; the agent claims that location's check jobs over the agent API and reports
// the results. An agent key can do nothing else: it identifies one location, never a person, and is refused on every other route.
//
// Only a SHA-256 hash of each key is stored, and the key is shown once. Keys don't expire unless the owner sets a date: an expired key silently
// stops monitoring, which is the opposite of what the product is for. A location may have two live keys, so a key can be replaced without
// stopping the agent.
package privatelocations

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/audit"
	"hawkeye/internal/auth"
	"hawkeye/internal/plans"
	"hawkeye/internal/results"
	"hawkeye/internal/validation"
)

const (
	// KeyPrefix starts every agent key, so a leaked one is easy to recognize, and is never mistaken for an API key ("hk_").
	KeyPrefix = "hka_"
	// MaxLiveKeys is how many unrevoked keys a location may have: the current one and its replacement.
	MaxLiveKeys    = 2
	shownPrefixLen = 12
	maxNameLen     = 60
	// RegionPrefix starts a private location's region code in check_jobs and check_results ("pl:<location id>").
	RegionPrefix = results.PrivateRegionPrefix
	// lastUsedRefresh limits how often an agent's requests write last_used_at and last_seen_at.
	lastUsedRefresh = 15 * time.Second
)

var (
	ErrNotFound = errors.New("private location not found")
	// ErrInvalid is any agent key that doesn't identify a live location: unknown, revoked, or its location deleted.
	ErrInvalid = errors.New("invalid agent key")
	ErrExpired = errors.New("agent key expired")
	// ErrTooManyKeys means the location already has MaxLiveKeys keys: revoke one first.
	ErrTooManyKeys = errors.New("this location already has two keys: revoke one before creating another")
	// ErrInUse means monitors still run from the location, so it can't be deleted.
	ErrInUse = errors.New("monitors still run from this location")
)

// Region is a location's region code in the check queue and in results.
func Region(id uuid.UUID) string { return RegionPrefix + id.String() }

// FromRegion returns the location a region code names, and whether it names one.
func FromRegion(region string) (uuid.UUID, bool) {
	rest, ok := strings.CutPrefix(region, RegionPrefix)
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(rest)
	return id, err == nil
}

// Location is a private location as the app shows it. The agent fields are what the agent last said about itself.
type Location struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	CreatedAt    time.Time  `json:"created_at"`
	LastSeenAt   *time.Time `json:"last_seen_at"`
	AgentVersion string     `json:"agent_version"`
	Hostname     string     `json:"agent_hostname"`
	Address      string     `json:"agent_address"`
	Capabilities []string   `json:"capabilities"`
	OfflineSince *time.Time `json:"offline_since"`
	// Online: the agent called in within the last 90 seconds (results.LocationOfflineAfter). A location whose agent never called in is
	// neither online nor offline (OfflineSince is null): it is waiting for its agent.
	Online bool `json:"online"`
	// OverPlan: beyond the number of locations the plan includes (the newest go first after a downgrade), so no checks run from it.
	OverPlan bool `json:"over_plan"`
	// UpdateNeededSince is set while the location's agent reports a version below MinAgentVersion: HawkEye refuses its claims, so no checks
	// run from it until it is updated. MinAgentVersion is then the version to install.
	UpdateNeededSince *time.Time   `json:"update_needed_since"`
	MinAgentVersion   string       `json:"min_agent_version,omitempty"`
	Monitors          []MonitorRef `json:"monitors"` // the monitors that run from it
}

// MonitorRef names a monitor that runs from a location.
type MonitorRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// Key is an agent key as the app shows it: never the key itself.
type Key struct {
	ID         uuid.UUID  `json:"id"`
	Prefix     string     `json:"prefix"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  *time.Time `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	Expired    bool       `json:"expired"`
}

// Agent is who an agent request comes from: one location of one organization.
type Agent struct {
	LocationID     uuid.UUID
	OrganizationID uuid.UUID
	KeyID          uuid.UUID
	Name           string
	// OverPlan: the location is beyond the organization's plan (after a downgrade), so it is given no work.
	OverPlan bool
}

// Region is the agent's location's region code.
func (a Agent) Region() string { return Region(a.LocationID) }

// Report is what an agent says about itself on each request. It is the customer's machine talking: shown in the app, never trusted.
type Report struct {
	Version      string
	Hostname     string
	Address      string // where the request came from (the server's view, not the agent's)
	Capabilities []string
}

type Service struct {
	pool  *pgxpool.Pool
	plans *plans.Service
	now   func() time.Time
	audit *audit.Recorder // records an agent connecting from a new address; nil records nothing
}

// WithAudit records in the security log when a location's agent connects from an address the location hasn't used before.
func (s *Service) WithAudit(r *audit.Recorder) *Service {
	s.audit = r
	return s
}

func NewService(pool *pgxpool.Pool, planSvc *plans.Service) *Service {
	return &Service{pool: pool, plans: planSvc, now: time.Now}
}

// WithClock replaces the clock, for tests.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", validation.New("name", "is required")
	case utf8.RuneCountInString(name) > maxNameLen:
		return "", validation.New("name", fmt.Sprintf("must be at most %d characters", maxNameLen))
	case strings.ContainsFunc(name, func(r rune) bool { return r < 0x20 || r == 0x7f }):
		return "", validation.New("name", "must not contain control characters")
	}
	return name, nil
}

// Create adds a location within the plan's limit and returns it with its first agent key, which is shown once.
func (s *Service) Create(ctx context.Context, orgID, userID uuid.UUID, name string) (Location, string, error) {
	name, err := cleanName(name)
	if err != nil {
		return Location{}, "", err
	}
	raw, err := newKey()
	if err != nil {
		return Location{}, "", err
	}
	var loc Location
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM organizations WHERE id = $1 FOR UPDATE`, orgID); err != nil {
			return err
		}
		if err := s.plans.CanCreatePrivateLocation(ctx, tx, orgID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO private_locations (organization_id, name, created_by) VALUES ($1, $2, $3) RETURNING id, name, created_at`,
			orgID, name, userID).Scan(&loc.ID, &loc.Name, &loc.CreatedAt); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO private_location_keys (location_id, key_hash, prefix, created_by) VALUES ($1, $2, $3, $4)`,
			loc.ID, auth.HashToken(raw), raw[:shownPrefixLen], userID)
		return err
	})
	if isUniqueViolation(err) {
		return Location{}, "", validation.New("name", "is already used by another of your private locations")
	}
	if err != nil {
		return Location{}, "", err
	}
	loc.Capabilities = []string{}
	return loc, raw, nil
}

// List returns the organization's locations, oldest first.
func (s *Service) List(ctx context.Context, orgID uuid.UUID) ([]Location, error) {
	rows, err := s.pool.Query(ctx, `SELECT l.id, l.name, l.created_at, l.last_seen_at, COALESCE(l.agent_version, ''), COALESCE(l.agent_hostname, ''),
			COALESCE(l.agent_addr, ''), l.capabilities, l.offline_since, COALESCE(`+results.LocationOnlineSQL+`, false), l.over_plan,
			l.update_needed_since, COALESCE((SELECT json_agg(json_build_object('id', m.id, 'name', m.name) ORDER BY lower(m.name), m.id) FROM monitors m
				WHERE m.organization_id = l.organization_id AND m.deleted_at IS NULL AND l.id = ANY(m.private_location_ids)), '[]')
		FROM private_locations l WHERE l.organization_id = $1 AND l.deleted_at IS NULL ORDER BY l.created_at, l.id`, orgID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Location, error) {
		var l Location
		err := r.Scan(&l.ID, &l.Name, &l.CreatedAt, &l.LastSeenAt, &l.AgentVersion, &l.Hostname, &l.Address, &l.Capabilities, &l.OfflineSince,
			&l.Online, &l.OverPlan, &l.UpdateNeededSince, &l.Monitors)
		if l.UpdateNeededSince != nil {
			l.MinAgentVersion = MinAgentVersion
		}
		return l, err
	})
}

// Keys lists a location's unrevoked keys, newest first.
func (s *Service) Keys(ctx context.Context, orgID, locationID uuid.UUID) ([]Key, error) {
	if err := s.exists(ctx, s.pool, orgID, locationID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT id, prefix, created_at, expires_at, last_used_at, COALESCE(expires_at <= $2, false) FROM private_location_keys
		WHERE location_id = $1 AND revoked_at IS NULL ORDER BY created_at DESC, id`, locationID, s.now())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Key, error) {
		var k Key
		err := r.Scan(&k.ID, &k.Prefix, &k.CreatedAt, &k.ExpiresAt, &k.LastUsedAt, &k.Expired)
		return k, err
	})
}

// CreateKey adds a key to a location (to replace the current one), shown once. A location holds at most MaxLiveKeys unrevoked keys.
func (s *Service) CreateKey(ctx context.Context, orgID, locationID, userID uuid.UUID, expiresAt *time.Time) (Key, string, error) {
	if expiresAt != nil && !expiresAt.After(s.now()) {
		return Key{}, "", validation.New("expires_at", "must be in the future")
	}
	raw, err := newKey()
	if err != nil {
		return Key{}, "", err
	}
	k := Key{Prefix: raw[:shownPrefixLen], ExpiresAt: expiresAt}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM private_locations WHERE id = $1 FOR UPDATE`, locationID); err != nil {
			return err
		}
		if err := s.exists(ctx, tx, orgID, locationID); err != nil {
			return err
		}
		var live int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM private_location_keys WHERE location_id = $1 AND revoked_at IS NULL`, locationID).Scan(&live); err != nil {
			return err
		}
		if live >= MaxLiveKeys {
			return ErrTooManyKeys
		}
		return tx.QueryRow(ctx, `INSERT INTO private_location_keys (location_id, key_hash, prefix, created_by, expires_at) VALUES ($1, $2, $3, $4, $5)
			RETURNING id, created_at`, locationID, auth.HashToken(raw), k.Prefix, userID, expiresAt).Scan(&k.ID, &k.CreatedAt)
	})
	if err != nil {
		return Key{}, "", err
	}
	return k, raw, nil
}

// Rename changes a location's name.
func (s *Service) Rename(ctx context.Context, orgID, locationID uuid.UUID, name string) (string, error) {
	name, err := cleanName(name)
	if err != nil {
		return "", err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE private_locations SET name = $3 WHERE id = $2 AND organization_id = $1 AND deleted_at IS NULL`,
		orgID, locationID, name)
	if isUniqueViolation(err) {
		return "", validation.New("name", "is already used by another of your private locations")
	}
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", ErrNotFound
	}
	return name, nil
}

// SetKeyExpiry sets when a key stops working, or clears it (nil: the key never expires, the default). An expired key can't be revived: the
// agent has stopped, and a new key is the clear way back. The expiry emails start over for the new date.
func (s *Service) SetKeyExpiry(ctx context.Context, orgID, locationID, keyID uuid.UUID, expiresAt *time.Time) (Key, error) {
	if expiresAt != nil && !expiresAt.After(s.now()) {
		return Key{}, validation.New("expires_at", "must be in the future")
	}
	var k Key
	var expired bool
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(k.expires_at <= $4, false) FROM private_location_keys k JOIN private_locations l ON l.id = k.location_id
		WHERE k.id = $3 AND l.id = $2 AND l.organization_id = $1 AND l.deleted_at IS NULL AND k.revoked_at IS NULL`,
		orgID, locationID, keyID, s.now()).Scan(&expired)
	if errors.Is(err, pgx.ErrNoRows) {
		return Key{}, ErrNotFound
	}
	if err != nil {
		return Key{}, err
	}
	if expired {
		return Key{}, validation.New("expires_at", "this key has already expired: create a new key instead")
	}
	err = s.pool.QueryRow(ctx, `UPDATE private_location_keys SET expires_at = $2, expiry_warned_at = NULL, expired_notified_at = NULL
		WHERE id = $1 RETURNING id, prefix, created_at, expires_at, last_used_at`, keyID, expiresAt).
		Scan(&k.ID, &k.Prefix, &k.CreatedAt, &k.ExpiresAt, &k.LastUsedAt)
	return k, err
}

// RevokeKey stops a key from working at once.
func (s *Service) RevokeKey(ctx context.Context, orgID, locationID, keyID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `UPDATE private_location_keys k SET revoked_at = now()
		FROM private_locations l
		WHERE k.id = $3 AND k.location_id = l.id AND l.id = $2 AND l.organization_id = $1 AND l.deleted_at IS NULL AND k.revoked_at IS NULL`,
		orgID, locationID, keyID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete removes a location and revokes its keys. It is refused while any monitor still runs from it, so no monitor is left with no place to
// run; the error lists nothing, and the caller shows which monitors (MonitorsUsing).
func (s *Service) Delete(ctx context.Context, orgID, locationID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM private_locations WHERE id = $1 FOR UPDATE`, locationID); err != nil {
			return err
		}
		if err := s.exists(ctx, tx, orgID, locationID); err != nil {
			return err
		}
		var used bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM monitors WHERE organization_id = $1 AND deleted_at IS NULL AND $2 = ANY(private_location_ids))`,
			orgID, locationID).Scan(&used); err != nil {
			return err
		}
		if used {
			return ErrInUse
		}
		if _, err := tx.Exec(ctx, `UPDATE private_location_keys SET revoked_at = now() WHERE location_id = $1 AND revoked_at IS NULL`, locationID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM check_jobs WHERE region = $1`, Region(locationID)); err != nil {
			return err
		}
		// An open outage ends here, quietly: the location is gone, not back. Its alerts not yet sent are skipped, so the dispatcher never
		// holds a delivery for a location it can no longer load.
		if _, err := tx.Exec(ctx, `UPDATE notification_deliveries SET status = 'skipped' WHERE status = 'pending'
			AND location_outage_id IN (SELECT id FROM private_location_outages WHERE location_id = $1)`, locationID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE private_location_outages SET ended_at = GREATEST(started_at, now())
			WHERE location_id = $1 AND ended_at IS NULL`, locationID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE private_locations SET deleted_at = now(), offline_since = NULL WHERE id = $1`, locationID)
		return err
	})
}

// MonitorsUsing names the organization's monitors that run from a location, for the message when it can't be deleted.
func (s *Service) MonitorsUsing(ctx context.Context, orgID, locationID uuid.UUID) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT name FROM monitors WHERE organization_id = $1 AND deleted_at IS NULL AND $2 = ANY(private_location_ids)
		ORDER BY lower(name)`, orgID, locationID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (s *Service) exists(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, orgID, locationID uuid.UUID) error {
	var one int
	err := db.QueryRow(ctx, `SELECT 1 FROM private_locations WHERE id = $1 AND organization_id = $2 AND deleted_at IS NULL`, locationID, orgID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// LooksLikeKey reports whether raw has the agent key form, so the API can tell an agent key from an API key before looking it up.
func LooksLikeKey(raw string) bool { return strings.HasPrefix(raw, KeyPrefix) }

// Authenticate resolves an agent key to its location, and records what the agent says about itself (at most every few seconds per key, so a
// busy agent doesn't add a write to every request).
func (s *Service) Authenticate(ctx context.Context, raw string, r Report) (Agent, error) {
	if !LooksLikeKey(raw) || len(raw) > 200 {
		return Agent{}, ErrInvalid
	}
	var a Agent
	var expiresAt, lastUsed *time.Time
	err := s.pool.QueryRow(ctx, `SELECT k.id, k.expires_at, k.last_used_at, l.id, l.organization_id, l.name, l.over_plan
		FROM private_location_keys k JOIN private_locations l ON l.id = k.location_id
		WHERE k.key_hash = $1 AND k.revoked_at IS NULL AND l.deleted_at IS NULL`, auth.HashToken(raw)).
		Scan(&a.KeyID, &expiresAt, &lastUsed, &a.LocationID, &a.OrganizationID, &a.Name, &a.OverPlan)
	if errors.Is(err, pgx.ErrNoRows) {
		return Agent{}, ErrInvalid
	}
	if err != nil {
		return Agent{}, fmt.Errorf("authenticate agent key: %w", err)
	}
	now := s.now()
	if expiresAt != nil && !expiresAt.After(now) {
		return Agent{}, ErrExpired
	}
	if lastUsed == nil || now.Sub(*lastUsed) >= lastUsedRefresh {
		if err := s.Seen(ctx, a, r, now); err != nil {
			return Agent{}, err
		}
	}
	return a, nil
}

// Seen records that the agent was heard from, with what it reported about itself (bounded, since it comes from the customer's machine).
func (s *Service) Seen(ctx context.Context, a Agent, r Report, at time.Time) error {
	caps := make([]string, 0, len(r.Capabilities))
	for _, c := range r.Capabilities {
		if len(caps) < 20 && len(c) <= 40 {
			caps = append(caps, c)
		}
	}
	if _, err := s.pool.Exec(ctx, `UPDATE private_location_keys SET last_used_at = $2 WHERE id = $1`, a.KeyID, at); err != nil {
		return err
	}
	var previous *string
	addr, host, version := bound(r.Address, 64), bound(r.Hostname, 255), bound(r.Version, 40)
	// An agent below MinAgentVersion is refused work, so its calls don't count as contact: its location goes offline once (instead of
	// coming back every time the agent retries) and shows "update needed" from update_needed_since. A supported agent clears it, and the
	// email record with it, so a later minimum can be told again. (An agent always reports its version; a caller without one is refused
	// work by the claim alone.)
	tooOld := version != "" && TooOld(version)
	// The address before this update comes from a subquery in FROM, which runs before the update (a CTE read only in RETURNING runs after
	// it and sees nothing); FOR UPDATE keeps two requests of the same agent from both logging one change.
	err := s.pool.QueryRow(ctx, `UPDATE private_locations l SET last_seen_at = CASE WHEN $7 THEN l.last_seen_at ELSE $2 END,
		agent_version = NULLIF($3, ''), agent_hostname = NULLIF($4, ''), agent_addr = NULLIF($5, ''), capabilities = $6,
		update_needed_since = CASE WHEN $7 THEN COALESCE(l.update_needed_since, $2) END,
		update_notified_at = CASE WHEN $7 THEN l.update_notified_at END
		FROM (SELECT agent_addr FROM private_locations WHERE id = $1 FOR UPDATE) old WHERE l.id = $1 RETURNING old.agent_addr`,
		a.LocationID, at, version, host, addr, caps, tooOld).Scan(&previous)
	if err != nil {
		return err
	}
	if addr != "" && (previous == nil || *previous != addr) {
		details := map[string]any{"address": addr, "hostname": host, "version": version}
		if previous != nil {
			details["previous"] = *previous
		}
		s.audit.Record(ctx, audit.Event{Action: audit.PrivateLocationNewAgent, OrganizationID: a.OrganizationID,
			Actor: audit.Actor{Type: audit.ActorSystem}, TargetType: "private_location", TargetID: a.LocationID.String(), TargetName: a.Name,
			Details: details})
	}
	return nil
}

// bound keeps the first n bytes of s, cut at a character boundary, without control characters.
func bound(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	for len(s) > n {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}

// newKey returns "hka_" followed by 256 random bits, URL-safe.
func newKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return KeyPrefix + base64.RawURLEncoding.EncodeToString(b), nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
