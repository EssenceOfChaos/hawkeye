package monitors

import (
	"context"

	"github.com/google/uuid"
)

// ResetStats starts the monitor's stats fresh from now: readers of uptime and history count from stats_since. Nothing is deleted.
func (s *Service) ResetStats(ctx context.Context, orgID, id uuid.UUID) (Monitor, error) {
	return s.setStatsSince(ctx, orgID, id, true)
}

// RestoreStats counts the monitor's earlier history again (what the plan still keeps).
func (s *Service) RestoreStats(ctx context.Context, orgID, id uuid.UUID) (Monitor, error) {
	return s.setStatsSince(ctx, orgID, id, false)
}

func (s *Service) setStatsSince(ctx context.Context, orgID, id uuid.UUID, reset bool) (Monitor, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE monitors SET stats_since = CASE WHEN $3 THEN now() END
		WHERE id = $1 AND organization_id = $2 AND deleted_at IS NULL`, id, orgID, reset)
	if err != nil {
		return Monitor{}, err
	}
	if tag.RowsAffected() == 0 {
		return Monitor{}, ErrNotFound
	}
	return s.Get(ctx, orgID, id)
}
