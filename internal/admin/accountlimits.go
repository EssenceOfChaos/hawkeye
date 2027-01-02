package admin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hawkeye/internal/plans"
	"hawkeye/internal/validation"
)

var (
	// ErrNoOrganization means no organization has the ID.
	ErrNoOrganization = errors.New("no such organization")
	// ErrNoSuchLimit means the account's plan doesn't have this limit, so raising it would do nothing.
	ErrNoSuchLimit = errors.New("the plan has no such limit")
	// ErrSubscriptionEnded means the account has the Free plan's limits because its subscription doesn't pay for another, where its own limits
	// don't count.
	ErrSubscriptionEnded = errors.New("the subscription grants no paid access")
)

// AccountLimits is one account's limits and which are its own. Like the rest of the staff page it carries no names or addresses.
type AccountLimits struct {
	ID              uuid.UUID `json:"id"`
	Org             string    `json:"org"` // the first 8 characters of ID, which is what the page shows
	Plan            string    `json:"plan"`
	Monitors        int       `json:"monitors"`
	ChecksPerMinute int       `json:"checks_per_minute"`
	Limits          []Limit   `json:"limits"` // plans.OwnLimits, in its order
}

// Limit is one limit that can be raised for an account.
type Limit struct {
	Name string `json:"name"`
	Plan *int   `json:"plan"` // nil: the plan has no such limit
	Own  *int   `json:"own"`  // nil: the plan's applies
}

// FindAccountLimits returns the accounts that account names: an organization's ID, or the email address of an owner, who may have several.
func FindAccountLimits(ctx context.Context, db DB, account string) ([]AccountLimits, error) {
	account = strings.TrimSpace(account)
	if id, err := uuid.Parse(account); err == nil {
		return accountLimits(ctx, db, `SELECT id FROM organizations WHERE id = $1`, id)
	}
	return accountLimits(ctx, db, `SELECT m.organization_id FROM organization_members m JOIN users u ON u.id = m.user_id
		WHERE m.role = 'owner' AND lower(u.email) = lower($1) ORDER BY m.organization_id`, account)
}

// raisedLimits returns the accounts with a limit of their own on the plan they are on.
func raisedLimits(ctx context.Context, db DB) ([]AccountLimits, error) {
	return accountLimits(ctx, db, `SELECT DISTINCT l.organization_id FROM account_limits l
		JOIN subscriptions s ON s.organization_id = l.organization_id AND s.plan_id = l.plan_id ORDER BY l.organization_id`)
}

func accountLimits(ctx context.Context, db DB, ids string, args ...any) ([]AccountLimits, error) {
	rows, err := db.Query(ctx, ids, args...)
	if err != nil {
		return nil, err
	}
	orgs, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	out := []AccountLimits{} // the page reads a list, never null
	for _, id := range orgs {
		l, err := limitsOf(ctx, db, id)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

func limitsOf(ctx context.Context, db DB, org uuid.UUID) (AccountLimits, error) {
	a := AccountLimits{ID: org, Org: org.String()[:8]}
	u, err := plans.NewService("").Usage(ctx, db, org)
	if err != nil {
		return a, err
	}
	a.Plan, a.Monitors, a.ChecksPerMinute = u.Plan.Name, u.MonitorsUsed, u.ChecksPerMinute
	plan, own, err := plans.LimitsOf(ctx, db, org)
	if err != nil {
		return a, err
	}
	for _, l := range plans.OwnLimits {
		v := Limit{Name: l.Name, Plan: l.Of(plan)}
		if n, ok := own[l.Name]; ok {
			v.Own = &n
		}
		a.Limits = append(a.Limits, v)
	}
	return a, nil
}

// SetAccountLimit raises one limit for one account, or puts the plan's back with nil. It returns the account as it is now, and the value it had
// of its own. Lowering a raised limit below what an account uses removes nothing: the account only can't add more.
func SetAccountLimit(ctx context.Context, db interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}, org uuid.UUID, name string, value *int) (now AccountLimits, before *int, err error) {
	i := slices.IndexFunc(plans.OwnLimits, func(l plans.OwnLimit) bool { return l.Name == name })
	if i < 0 {
		return now, nil, validation.New("limit", "isn't a limit that can be raised for one account")
	}
	limit := plans.OwnLimits[i]
	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		// Locked, so the value it had is the one this replaces when two people change it at once, and the plan can't change meanwhile.
		var status string
		err := tx.QueryRow(ctx, `SELECT status FROM subscriptions WHERE organization_id = $1 FOR UPDATE`, org).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoOrganization
		}
		if err != nil {
			return err
		}
		plan, own, err := plans.LimitsOf(ctx, tx, org)
		if err != nil {
			return err
		}
		if n, ok := own[name]; ok {
			before = &n
		}
		if value == nil {
			_, err = tx.Exec(ctx, `DELETE FROM account_limits l USING subscriptions s
				WHERE s.organization_id = $1 AND l.organization_id = s.organization_id AND l.plan_id = s.plan_id AND l.name = $2`, org, name)
		} else {
			if !plans.GrantsPaidAccess(status) {
				return ErrSubscriptionEnded
			}
			at := limit.Of(plan)
			if at == nil {
				return ErrNoSuchLimit
			}
			if *value <= *at || *value > limit.Max {
				return validation.New("value", fmt.Sprintf("must be more than the plan's %d, and at most %d", *at, limit.Max))
			}
			_, err = tx.Exec(ctx, `INSERT INTO account_limits (organization_id, plan_id, name, value)
				SELECT organization_id, plan_id, $2, $3 FROM subscriptions WHERE organization_id = $1
				ON CONFLICT (organization_id, plan_id, name) DO UPDATE SET value = EXCLUDED.value, set_at = now()`, org, name, *value)
		}
		if err != nil {
			return err
		}
		now, err = limitsOf(ctx, tx, org)
		return err
	})
	return now, before, err
}
