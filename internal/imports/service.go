package imports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/maintenance"
	"hawkeye/internal/metrics"
	"hawkeye/internal/monitors"
	"hawkeye/internal/notifications"
	"hawkeye/internal/plans"
	"hawkeye/internal/secrets"
	"hawkeye/internal/statuspage"
	"hawkeye/internal/statuspagedomains"
)

// PreviewLifetime is how long a preview can be applied, and how long the credentials it carries are kept.
const PreviewLifetime = 24 * time.Hour

var (
	ErrNotFound = errors.New("import not found")
	ErrExpired  = errors.New("this preview has expired")
	ErrApplied  = errors.New("this preview was already applied")
	// ErrSecretsUnreadable: the credentials stored with a preview could not be opened (the encryption key changed, or the value is damaged).
	ErrSecretsUnreadable = errors.New("the credentials stored with this preview could not be read")
)

// Deps are the services an import creates things through, so every rule they enforce (URL checks, plan limits, encrypted credentials)
// applies unchanged.
type Deps struct {
	Monitors     *monitors.Service
	Destinations *notifications.Service
	Maintenance  *maintenance.Service
	StatusPages  *statuspage.Service
	PageDomains  *statuspagedomains.Service
	AppBaseURL   string // builds heartbeat ping addresses
}

// Service stores import previews and applies them.
type Service struct {
	pool *pgxpool.Pool
	box  *secrets.Box
	deps Deps
	m    *metrics.Metrics
}

func NewService(pool *pgxpool.Pool, box *secrets.Box, deps Deps, m *metrics.Metrics) *Service {
	return &Service{pool: pool, box: box, deps: deps, m: m}
}

// Stored is a saved import: its preview and, once applied, the result.
type Stored struct {
	ID        uuid.UUID  `json:"id"`
	Source    string     `json:"source"`
	Preview   Preview    `json:"preview"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt time.Time  `json:"expires_at"`
	AppliedAt *time.Time `json:"applied_at"`
	Result    *Result    `json:"result"`
}

// Result is what applying created, found already there, left out and couldn't create, and what the person must do themselves.
type Result struct {
	Created  []ResultItem `json:"created"`
	Existing []ResultItem `json:"existing"`
	Skipped  []ResultItem `json:"skipped"`
	Failed   []ResultItem `json:"failed"`
	ToDo     []string     `json:"to_do"`
	// WebhookSecrets are the signing secrets of webhook destinations made by this apply, by ref. They are returned once and never stored.
	WebhookSecrets map[string]string `json:"webhook_secrets,omitempty"`
}

// ResultItem is one object in a result.
type ResultItem struct {
	Ref    string     `json:"ref"`
	Kind   string     `json:"kind"`
	Name   string     `json:"name"`
	ID     *uuid.UUID `json:"id,omitempty"`
	Reason Reason     `json:"reason,omitempty"`
	Text   string     `json:"text,omitempty"`
}

// Save stores a preview and its secrets (sealed, bound to the import's ID), and counts its gaps.
func (s *Service) Save(ctx context.Context, orgID, userID uuid.UUID, p Preview, sec Secrets) (Stored, error) {
	id := uuid.New()
	raw, err := json.Marshal(sec)
	if err != nil {
		return Stored{}, err
	}
	sealed, err := s.box.Seal(string(raw), id.String())
	if err != nil {
		return Stored{}, err
	}
	gaps := CountGaps(p)
	var createdBy *uuid.UUID
	if userID != uuid.Nil {
		createdBy = &userID
	}
	st := Stored{ID: id, Source: p.Source, Preview: p}
	err = s.pool.QueryRow(ctx, `INSERT INTO imports (id, organization_id, created_by, source, preview, secrets, expires_at, gaps)
		VALUES ($1, $2, $3, $4, $5, $6, now() + $7::interval, $8) RETURNING created_at, expires_at`,
		id, orgID, createdBy, p.Source, p, sealed, fmt.Sprintf("%d seconds", int(PreviewLifetime.Seconds())), gaps).Scan(&st.CreatedAt, &st.ExpiresAt)
	if err != nil {
		return Stored{}, err
	}
	if s.m != nil {
		for r, g := range gaps {
			s.m.ImportGaps.WithLabelValues(p.Source, string(r), "noted").Add(float64(g.Items))
		}
		s.m.Imports.WithLabelValues(p.Source, "previewed").Inc()
	}
	return st, nil
}

// Started counts an account read beginning, whether or not it ends in a preview.
func (s *Service) Started(source string) {
	if s.m != nil {
		s.m.Imports.WithLabelValues(source, "started").Inc()
	}
}

// Room is how much the organization's plan has left for an import: monitors (from the plan's usage), status pages and alert destinations.
func (s *Service) Room(ctx context.Context, orgID uuid.UUID, p plans.Plan, monitorsUsed int) (Usage, error) {
	var pages, dests int
	if err := s.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM status_pages WHERE organization_id = $1),
		(SELECT count(*) FROM notification_settings WHERE organization_id = $1)`, orgID).Scan(&pages, &dests); err != nil {
		return Usage{}, err
	}
	return Usage{MonitorsLeft: max(0, p.MaxMonitors-monitorsUsed), StatusPagesLeft: max(0, p.MaxStatusPages-pages),
		DestinationsLeft: max(0, notifications.MaxSettingsPerOrganization-dests)}, nil
}

// Get reads one of the organization's imports. One whose details were cleared is not found.
func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (Stored, error) {
	var st Stored
	// An apply claimed longer ago than one can run, with no result, stopped partway (a restart): it reads as not applied, so it can be finished.
	err := s.pool.QueryRow(ctx, `SELECT id, source, preview, created_at, expires_at,
			CASE WHEN result IS NULL AND applied_at < now() - make_interval(secs => $3) THEN NULL ELSE applied_at END, result
		FROM imports WHERE id = $1 AND organization_id = $2 AND preview IS NOT NULL`, id, orgID, ApplyTimeout.Seconds()).
		Scan(&st.ID, &st.Source, &st.Preview, &st.CreatedAt, &st.ExpiresAt, &st.AppliedAt, &st.Result)
	if errors.Is(err, pgx.ErrNoRows) {
		return Stored{}, ErrNotFound
	}
	return st, err
}
