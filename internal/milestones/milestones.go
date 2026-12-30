// Package milestones records moments worth sharing (docs/plan-share-milestones.md): an organization's first monitor, 30 and 100 days of
// monitoring, a month of very high uptime, and its first incident resolved. Each is reached at most once per organization. The app shows each
// member a one-time card to share it on X or Telegram; the post says only what HawkEye measured.
//
// The first monitor is recorded where monitors are created (RecordFirstMonitor), so its card shows at once. The others are found by Job, a worker
// pass that runs every MILESTONES_INTERVAL.
package milestones

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	KindFirstMonitor          = "first_monitor"
	KindDays30                = "days_30"
	KindDays100               = "days_100"
	KindUptime                = "uptime"
	KindFirstIncidentResolved = "first_incident_resolved"
)

const (
	// ShowFor is how long after a milestone is reached its card may still be shown: news, not history.
	ShowFor = 14 * 24 * time.Hour
	// Gap is the least time between two cards for one person, so the cards never nag.
	Gap = 7 * 24 * time.Hour
)

// Actions a person can take on a card. An empty action records only that it was shown.
const (
	ActionSharedX        = "shared_x"
	ActionSharedTelegram = "shared_telegram"
	ActionDismissed      = "dismissed"
)

var ErrNotFound = errors.New("milestone not found")

// ErrInvalidAction is returned for an action outside the list above.
var ErrInvalidAction = errors.New("unknown action")

// Milestone is one organization's milestone as the app shows it. Detail carries the figures the post needs: for the uptime milestone `percent`
// and `checks`; for the first incident `incident_id` and `seconds` (from start to resolution).
type Milestone struct {
	ID        uuid.UUID      `json:"id"`
	Kind      string         `json:"kind"`
	ReachedAt time.Time      `json:"reached_at"`
	Detail    map[string]any `json:"detail"`
}

// Execer is a pool or a transaction.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// RecordFirstMonitor records the organization's first monitor, if it isn't recorded yet. Called in the transaction that creates a monitor.
func RecordFirstMonitor(ctx context.Context, db Execer, orgID uuid.UUID) error {
	_, err := db.Exec(ctx, `INSERT INTO milestones (organization_id, kind) VALUES ($1, $2) ON CONFLICT DO NOTHING`, orgID, KindFirstMonitor)
	return err
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Next is the milestone the person should be shown now in this organization, or nil. Nothing is shown when they turned the cards off, before
// their address is verified (they get no alerts yet), during an open incident, within Gap of their last card, or for a milestone older than ShowFor. The newest waiting milestone wins, and 30 days gives way to
// 100 days when both are waiting.
func (s *Service) Next(ctx context.Context, userID, orgID uuid.UUID, now time.Time) (*Milestone, error) {
	var m Milestone
	var detail []byte
	err := s.pool.QueryRow(ctx, `SELECT ms.id, ms.kind, ms.reached_at, ms.detail
		FROM milestones ms JOIN users u ON u.id = $2
		WHERE ms.organization_id = $1 AND u.share_prompts_off_at IS NULL AND u.email_verified_at IS NOT NULL AND ms.reached_at > $3::timestamptz - $4::interval
		  AND NOT EXISTS (SELECT 1 FROM milestone_views v WHERE v.milestone_id = ms.id AND v.user_id = $2)
		  AND NOT EXISTS (SELECT 1 FROM milestone_views v WHERE v.user_id = $2 AND v.shown_at > $3::timestamptz - $5::interval)
		  AND NOT (ms.kind = $6 AND EXISTS (SELECT 1 FROM milestones h WHERE h.organization_id = ms.organization_id AND h.kind = $7))
		  AND NOT EXISTS (SELECT 1 FROM incidents i JOIN monitors mo ON mo.id = i.monitor_id WHERE mo.organization_id = $1 AND i.status = 'open')
		ORDER BY ms.reached_at DESC
		LIMIT 1`, orgID, userID, now, ShowFor, Gap, KindDays30, KindDays100).Scan(&m.ID, &m.Kind, &m.ReachedAt, &detail)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(detail, &m.Detail); err != nil {
		return nil, err
	}
	return &m, nil
}

// View records that the person was shown the milestone's card, and what they did with it. Showing it again or acting on it later keeps the first
// shown time; a later action replaces an earlier one. ErrNotFound when the milestone isn't the organization's.
func (s *Service) View(ctx context.Context, userID, orgID, id uuid.UUID, action string) error {
	switch action {
	case "", ActionSharedX, ActionSharedTelegram, ActionDismissed:
	default:
		return ErrInvalidAction
	}
	tag, err := s.pool.Exec(ctx, `INSERT INTO milestone_views (milestone_id, user_id, action)
		SELECT ms.id, $2, NULLIF($4, '') FROM milestones ms WHERE ms.id = $3 AND ms.organization_id = $1
		ON CONFLICT (milestone_id, user_id) DO UPDATE SET action = COALESCE(EXCLUDED.action, milestone_views.action)`, orgID, userID, id, action)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Enabled says whether the person is shown milestone cards (on by default).
func (s *Service) Enabled(ctx context.Context, userID uuid.UUID) (bool, error) {
	var on bool
	err := s.pool.QueryRow(ctx, `SELECT share_prompts_off_at IS NULL FROM users WHERE id = $1`, userID).Scan(&on)
	return on, err
}

// SetEnabled turns the person's milestone cards on or off.
func (s *Service) SetEnabled(ctx context.Context, userID uuid.UUID, on bool) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET share_prompts_off_at = CASE WHEN $2 THEN NULL ELSE COALESCE(share_prompts_off_at, now()) END
		WHERE id = $1`, userID, on)
	return err
}

// Exported is one card a person was shown, for their data export.
type Exported struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	Kind           string    `json:"kind"`
	ReachedAt      time.Time `json:"reached_at"`
	ShownAt        time.Time `json:"shown_at"`
	Action         *string   `json:"action"` // shared_x, shared_telegram, dismissed, or null when only shown
}

// Querier is a pool or a transaction that can read rows.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// ForUser lists the milestone cards the person was shown and what they did with them, oldest first.
func ForUser(ctx context.Context, db Querier, userID uuid.UUID) ([]Exported, error) {
	rows, err := db.Query(ctx, `SELECT ms.organization_id, ms.kind, ms.reached_at, v.shown_at, v.action
		FROM milestone_views v JOIN milestones ms ON ms.id = v.milestone_id WHERE v.user_id = $1 ORDER BY v.shown_at, ms.kind`, userID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Exported, error) {
		var e Exported
		err := r.Scan(&e.OrganizationID, &e.Kind, &e.ReachedAt, &e.ShownAt, &e.Action)
		return e, err
	})
	if out == nil {
		out = []Exported{}
	}
	return out, err
}
