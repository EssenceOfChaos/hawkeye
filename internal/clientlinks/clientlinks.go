// Package clientlinks manages client view-only links (docs/plan-client-links.md): a private address per client, for one tag, that shows that
// tag's monitors, uptime, incidents and monthly reports with no login.
//
// The address holds a random token. Only its SHA-256 hash is stored, as for API keys, so a database leak holds no working links; the address is
// returned once, when a link is made or replaced, and never again. Revoking deletes the link; deleting its tag deletes it too.
package clientlinks

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/plans"
	"hawkeye/internal/validation"
)

// ErrNotFound: no link with that ID in the organization.
var ErrNotFound = errors.New("client link not found")

const (
	// MaxNameLength bounds the client's name, the public page's title.
	MaxNameLength = 100
	// hintLength is how many of the token's characters are kept to tell links apart.
	hintLength = 6
)

// Link is a client link as the agency sees it: never the token itself.
type Link struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	TagID        uuid.UUID  `json:"tag_id"`
	TagName      string     `json:"tag_name"`
	Monitors     int        `json:"monitors"`   // how many monitors carry the tag now
	TokenHint    string     `json:"token_hint"` // the address's first characters
	ShowCauses   bool       `json:"show_causes"`
	ShowReports  bool       `json:"show_reports"`
	ExpiresAt    *time.Time `json:"expires_at"`
	CreatedBy    *string    `json:"created_by"` // the email of the person who made it, while they have an account
	CreatedAt    time.Time  `json:"created_at"`
	ReplacedAt   *time.Time `json:"replaced_at"`
	LastViewedAt *time.Time `json:"last_viewed_at"`
}

// Input creates a link. ShowCauses defaults to false and ShowReports to true.
type Input struct {
	Name        string     `json:"name"`
	TagID       uuid.UUID  `json:"tag_id"`
	ShowCauses  *bool      `json:"show_causes"`
	ShowReports *bool      `json:"show_reports"`
	ExpiresAt   *time.Time `json:"expires_at"`
}

// Update changes a link; fields left out keep their value. ExpiresAt set to null removes the expiry.
type Update struct {
	Name        *string      `json:"name"`
	TagID       *uuid.UUID   `json:"tag_id"`
	ShowCauses  *bool        `json:"show_causes"`
	ShowReports *bool        `json:"show_reports"`
	ExpiresAt   OptionalTime `json:"expires_at"`
}

// OptionalTime tells a time left out (Set false) from one sent as null (Set true, Value nil).
type OptionalTime struct {
	Set   bool
	Value *time.Time
}

func (o *OptionalTime) UnmarshalJSON(b []byte) error {
	o.Set = true
	if strings.TrimSpace(string(b)) == "null" {
		o.Value = nil
		return nil
	}
	var t time.Time
	if err := t.UnmarshalJSON(b); err != nil {
		return err
	}
	o.Value = &t
	return nil
}

// Service stores client links.
type Service struct {
	pool  *pgxpool.Pool
	plans *plans.Service
	now   func() time.Time

	mu    sync.Mutex
	cache map[string]cachedView // public pages by token hash (view.go)
}

func NewService(pool *pgxpool.Pool, p *plans.Service) *Service {
	return &Service{pool: pool, plans: p, now: time.Now, cache: map[string]cachedView{}}
}

const cols = `l.id, l.name, l.tag_id, t.name,
	(SELECT count(*) FROM monitor_tags mt JOIN monitors m ON m.id = mt.monitor_id AND m.deleted_at IS NULL WHERE mt.tag_id = l.tag_id),
	l.token_hint, l.show_causes, l.show_reports, l.expires_at, u.email, l.created_at, l.replaced_at, l.last_viewed_at
	FROM client_links l JOIN tags t ON t.id = l.tag_id LEFT JOIN users u ON u.id = l.created_by`

func scan(row pgx.Row) (Link, error) {
	var l Link
	err := row.Scan(&l.ID, &l.Name, &l.TagID, &l.TagName, &l.Monitors, &l.TokenHint, &l.ShowCauses, &l.ShowReports, &l.ExpiresAt, &l.CreatedBy,
		&l.CreatedAt, &l.ReplacedAt, &l.LastViewedAt)
	return l, err
}

// List returns the organization's links, oldest first.
func (s *Service) List(ctx context.Context, orgID uuid.UUID) ([]Link, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+cols+` WHERE l.organization_id = $1 ORDER BY l.created_at, l.id`, orgID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Link, error) { return scan(r) })
	if out == nil {
		out = []Link{}
	}
	return out, err
}

// Get returns one of the organization's links. Another organization's link is ErrNotFound.
func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (Link, error) {
	return get(ctx, s.pool, orgID, id)
}

func get(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, orgID, id uuid.UUID) (Link, error) {
	l, err := scan(q.QueryRow(ctx, `SELECT `+cols+` WHERE l.id = $1 AND l.organization_id = $2`, id, orgID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Link{}, ErrNotFound
	}
	return l, err
}

// Create makes a link within the plan's limit and returns it with its token, which is never available again.
func (s *Service) Create(ctx context.Context, orgID, userID uuid.UUID, in Input) (Link, string, error) {
	name, err := s.validate(in.Name, in.ExpiresAt)
	if err != nil {
		return Link{}, "", err
	}
	showCauses, showReports := false, true
	if in.ShowCauses != nil {
		showCauses = *in.ShowCauses
	}
	if in.ShowReports != nil {
		showReports = *in.ShowReports
	}
	token, hash, err := newToken()
	if err != nil {
		return Link{}, "", err
	}
	var out Link
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockOrg(ctx, tx, orgID); err != nil {
			return err
		}
		if err := s.plans.CanCreateClientLink(ctx, tx, orgID); err != nil {
			return err
		}
		if err := tagInOrg(ctx, tx, orgID, in.TagID); err != nil {
			return err
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO client_links (organization_id, tag_id, name, token_hash, token_hint, show_causes, show_reports, expires_at, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
			orgID, in.TagID, name, hash, token[:hintLength], showCauses, showReports, in.ExpiresAt, userID).Scan(&id); err != nil {
			return err
		}
		out, err = get(ctx, tx, orgID, id)
		return err
	})
	if err != nil {
		return Link{}, "", err
	}
	return out, token, nil
}

// Edit changes a link's name, tag, switches or expiry. Its address stays the same. It works above the plan's limit (after a downgrade), like
// editing a status page.
func (s *Service) Edit(ctx context.Context, orgID, id uuid.UUID, in Update) (Link, error) {
	var out Link
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		cur, err := get(ctx, tx, orgID, id)
		if err != nil {
			return err
		}
		name, tagID, showCauses, showReports, expires := cur.Name, cur.TagID, cur.ShowCauses, cur.ShowReports, cur.ExpiresAt
		if in.Name != nil {
			name = *in.Name
		}
		if in.TagID != nil {
			tagID = *in.TagID
		}
		if in.ShowCauses != nil {
			showCauses = *in.ShowCauses
		}
		if in.ShowReports != nil {
			showReports = *in.ShowReports
		}
		newExpiry := (*time.Time)(nil)
		if in.ExpiresAt.Set {
			expires, newExpiry = in.ExpiresAt.Value, in.ExpiresAt.Value
		}
		// Only a newly set expiry must be in the future: an edit to a link that already expired can still change its name.
		if name, err = s.validate(name, newExpiry); err != nil {
			return err
		}
		if tagID != cur.TagID {
			if err := tagInOrg(ctx, tx, orgID, tagID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE client_links SET name = $3, tag_id = $4, show_causes = $5, show_reports = $6, expires_at = $7
			WHERE id = $1 AND organization_id = $2`, id, orgID, name, tagID, showCauses, showReports, expires); err != nil {
			return err
		}
		out, err = get(ctx, tx, orgID, id)
		return err
	})
	if err == nil {
		s.Forget() // the page shows the new settings on the next request
	}
	return out, err
}

// Replace gives a link a new address and returns its token; the old address stops working at once. The link keeps its settings.
func (s *Service) Replace(ctx context.Context, orgID, id uuid.UUID) (Link, string, error) {
	token, hash, err := newToken()
	if err != nil {
		return Link{}, "", err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE client_links SET token_hash = $3, token_hint = $4, replaced_at = now() WHERE id = $1 AND organization_id = $2`,
		id, orgID, hash, token[:hintLength])
	if err != nil {
		return Link{}, "", err
	}
	if tag.RowsAffected() == 0 {
		return Link{}, "", ErrNotFound
	}
	s.Forget() // the old address stops working on the next request
	l, err := s.Get(ctx, orgID, id)
	return l, token, err
}

// Revoke deletes a link; its address stops working at once. It returns the link as it was, for the security log.
func (s *Service) Revoke(ctx context.Context, orgID, id uuid.UUID) (Link, error) {
	cur, err := s.Get(ctx, orgID, id)
	if err != nil {
		return Link{}, err
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM client_links WHERE id = $1 AND organization_id = $2`, id, orgID)
	if err != nil {
		return Link{}, err
	}
	if tag.RowsAffected() == 0 {
		return Link{}, ErrNotFound
	}
	s.Forget() // the address stops working on the next request
	return cur, nil
}

// CountForTag is how many of the organization's links show a tag, so deleting the tag can say what stops working.
func (s *Service) CountForTag(ctx context.Context, orgID, tagID uuid.UUID) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM client_links WHERE organization_id = $1 AND tag_id = $2`, orgID, tagID).Scan(&n)
	return n, err
}

// validate checks the name and, when one is being set, that the expiry is in the future. It returns the trimmed name.
func (s *Service) validate(name string, expires *time.Time) (string, error) {
	bad := map[string]string{}
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || utf8.RuneCountInString(name) > MaxNameLength {
		bad["name"] = "must be 1 to 100 characters: the client's name, shown as the page's title"
	}
	if expires != nil && !expires.After(s.now()) {
		bad["expires_at"] = "must be in the future"
	}
	if len(bad) > 0 {
		return "", &validation.Error{Fields: bad}
	}
	return name, nil
}

func tagInOrg(ctx context.Context, tx pgx.Tx, orgID, tagID uuid.UUID) error {
	var one int
	err := tx.QueryRow(ctx, `SELECT 1 FROM tags WHERE id = $1 AND organization_id = $2`, tagID, orgID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return validation.New("tag_id", "isn't one of this organization's tags")
	}
	return err
}

func lockOrg(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	var one int
	err := tx.QueryRow(ctx, `SELECT 1 FROM organizations WHERE id = $1 FOR UPDATE`, orgID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// newToken returns a new address token (128 random bits, 22 URL-safe characters, as ping tokens) and the hash that is stored.
func newToken() (string, []byte, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	return token, Hash(token), nil
}

// Hash is what is stored for a token, and what a public request is looked up by.
func Hash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// ValidToken reports whether s has the shape of a token, so a public request with anything else is refused without a query.
func ValidToken(s string) bool {
	if len(s) != 22 {
		return false
	}
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}
