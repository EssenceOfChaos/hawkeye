package admin

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hawkeye/internal/plans"
	"hawkeye/internal/validation"
)

// MaxCheckLimit is the highest limit staff can give one account: a typing mistake above it is refused.
const MaxCheckLimit = 1_000_000

var (
	// ErrNoOrganization means no organization has the ID.
	ErrNoOrganization = errors.New("no such organization")
	// ErrNoCheckLimit means the account's plan doesn't limit checks a minute, so a limit of its own would do nothing.
	ErrNoCheckLimit = errors.New("the plan has no limit on checks a minute")
)

// CheckLimit is one account's checks a minute and what holds them (docs/plan-fifteen-second-checks.md). Like the rest of the staff page it
// carries no names or addresses.
type CheckLimit struct {
	ID              uuid.UUID `json:"id"`
	Org             string    `json:"org"` // the first 8 characters of ID, which is what the page shows
	Plan            string    `json:"plan"`
	ChecksPerMinute int       `json:"checks_per_minute"`
	PlanLimit       *int      `json:"plan_limit"` // nil: the plan has none
	OwnLimit        *int      `json:"own_limit"`  // nil: the plan's applies
}

// FindCheckLimits returns the accounts that account names: an organization's ID, or the email address of an owner, who may have several.
func FindCheckLimits(ctx context.Context, db DB, account string) ([]CheckLimit, error) {
	account = strings.TrimSpace(account)
	if id, err := uuid.Parse(account); err == nil {
		return checkLimits(ctx, db, `SELECT id FROM organizations WHERE id = $1`, id)
	}
	return checkLimits(ctx, db, `SELECT m.organization_id FROM organization_members m JOIN users u ON u.id = m.user_id
		WHERE m.role = 'owner' AND lower(u.email) = lower($1) ORDER BY m.organization_id`, account)
}

// ownCheckLimits returns the accounts with a limit of their own.
func ownCheckLimits(ctx context.Context, db DB) ([]CheckLimit, error) {
	return checkLimits(ctx, db, `SELECT organization_id FROM subscriptions WHERE max_checks_per_minute IS NOT NULL ORDER BY organization_id`)
}

func checkLimits(ctx context.Context, db DB, ids string, args ...any) ([]CheckLimit, error) {
	rows, err := db.Query(ctx, ids, args...)
	if err != nil {
		return nil, err
	}
	orgs, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	out := []CheckLimit{} // the page reads a list, never null
	for _, id := range orgs {
		l, err := checkLimit(ctx, db, id)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

func checkLimit(ctx context.Context, db DB, org uuid.UUID) (CheckLimit, error) {
	l := CheckLimit{ID: org, Org: org.String()[:8]}
	p, err := plans.EffectivePlan(ctx, db, org)
	if err != nil {
		return l, err
	}
	l.Plan = p.Name
	if l.ChecksPerMinute, err = plans.ChecksPerMinute(ctx, db, org, p); err != nil {
		return l, err
	}
	var plan *int
	err = db.QueryRow(ctx, `SELECT s.max_checks_per_minute, p.max_checks_per_minute FROM subscriptions s JOIN plans p ON p.id = s.plan_id
		WHERE s.organization_id = $1`, org).Scan(&l.OwnLimit, &plan)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return l, err
	}
	if p.MaxChecksPerMinute != nil { // nil too when a subscription that ended has put the account back on Free
		l.PlanLimit = plan
	}
	return l, nil
}

// SetCheckLimit gives one account its own limit on checks a minute, or the plan's again with nil. It returns the account as it is now, and the
// limit it had of its own. An account already over a lowered limit keeps its checks; it can't add more (plans.GuardCheckRate).
func SetCheckLimit(ctx context.Context, db interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}, org uuid.UUID, limit *int) (now CheckLimit, before *int, err error) {
	if limit != nil && (*limit < 1 || *limit > MaxCheckLimit) {
		return now, nil, validation.New("max_checks_per_minute", "must be between 1 and 1,000,000")
	}
	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		// Locked, so the limit it had is the one this replaces when two people change it at once.
		err := tx.QueryRow(ctx, `SELECT max_checks_per_minute FROM subscriptions WHERE organization_id = $1 FOR UPDATE`, org).Scan(&before)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoOrganization
		}
		if err != nil {
			return err
		}
		if limit != nil {
			p, err := plans.EffectivePlan(ctx, tx, org)
			if err != nil {
				return err
			}
			if p.MaxChecksPerMinute == nil {
				return ErrNoCheckLimit
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE subscriptions SET max_checks_per_minute = $2 WHERE organization_id = $1`, org, limit); err != nil {
			return err
		}
		now, err = checkLimit(ctx, tx, org)
		return err
	})
	return now, before, err
}
