package plans

import (
	"context"
	"fmt"
	"math"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// checksPerMinute is how many checks a minute the organization's running monitors make together under plan p. A check counts once from each
// place it runs, as the scheduler queues it: the monitor's private locations, or its regions up to the plan's maximum (one when none is
// chosen). A multi-step check counts as one. Heartbeats aren't checked, and re-checks aren't counted.
func checksPerMinute(ctx context.Context, db DB, orgID uuid.UUID, p Plan) (float64, error) {
	var n float64
	err := db.QueryRow(ctx, `SELECT COALESCE(round(sum(60.0 / GREATEST(check_interval_seconds, $2) * CASE
			WHEN cardinality(private_location_ids) > 0 THEN cardinality(private_location_ids)
			ELSE GREATEST(1, LEAST(cardinality(regions), $3)) END), 3), 0)::float8
		FROM monitors WHERE organization_id = $1 AND enabled AND NOT plan_paused AND deleted_at IS NULL AND kind <> 'heartbeat'`,
		orgID, p.MinimumCheckIntervalSeconds, p.MaxRegions).Scan(&n)
	return n, err
}

// ChecksPerMinute is checksPerMinute as people are shown it: a whole number, rounded up.
func ChecksPerMinute(ctx context.Context, db DB, orgID uuid.UUID, p Plan) (int, error) {
	n, err := checksPerMinute(ctx, db, orgID, p)
	return int(math.Ceil(n)), err
}

// GuardCheckRate holds a change to the organization's monitors to its checks a minute (Plan.MaxChecksPerMinute). Call it in the change's
// transaction before anything that could add checks is written, and the function it returns after: that returns a *LimitError when the change
// takes the account over its limit, or further over. A change that adds no checks is never refused, so an account over its limit (it was
// lowered) can still be edited and slowed down.
//
// On a plan with a limit it locks the organization's row until the transaction ends, so two changes can't both take what is left. Lock monitor
// rows first, as every other change does.
func (s *Service) GuardCheckRate(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (after func() error, err error) {
	p, err := EffectivePlan(ctx, tx, orgID)
	if err != nil {
		return nil, err
	}
	if p.MaxChecksPerMinute == nil {
		return func() error { return nil }, nil
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM organizations WHERE id = $1 FOR UPDATE`, orgID); err != nil {
		return nil, err
	}
	before, err := checksPerMinute(ctx, tx, orgID, p)
	if err != nil {
		return nil, err
	}
	return func() error {
		now, err := checksPerMinute(ctx, tx, orgID, p)
		if err != nil {
			return err
		}
		if limit := *p.MaxChecksPerMinute; now > float64(limit) && now > before {
			return s.limitError(ctx, tx, LimitCheckRate, limit, int(math.Ceil(now)), p)
		}
		return nil
	}, nil
}

func (e *LimitError) checkRateMessage() string {
	return fmt.Sprintf("This would make %s checks a minute, and your account can make %s. Each location a monitor is checked from counts. "+
		"Check some monitors less often or from fewer locations, or contact us to raise the limit.", thousands(e.Used), thousands(e.Limit))
}

// thousands writes n with commas: 12,500.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
