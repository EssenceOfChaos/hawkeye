package maintenance

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/validation"
)

// QuickDurations are the lengths, in minutes, offered for maintenance started from a monitor's menu.
var QuickDurations = []int{15, 30, 60, 120, 240}

// ErrNothingToEnd: no active window covers only this monitor (its maintenance, if any, also covers others: end it on the Maintenance page).
var ErrNothingToEnd = errors.New("no maintenance of this monitor's own to end")

// Ended names a window EndFor ended.
type Ended struct {
	ID   uuid.UUID
	Name string
}

// StartFor puts one monitor in maintenance from now for minutes (one of QuickDurations): an ordinary one-off window for that monitor only,
// named after it, so it also shows on the Maintenance page. The plan and the window limit apply as for any window.
func (s *Service) StartFor(ctx context.Context, orgID, monitorID uuid.UUID, monitorName string, minutes int) (Window, error) {
	if !slices.Contains(QuickDurations, minutes) {
		return Window{}, validation.New("duration_minutes", "must be 15, 30, 60, 120 or 240")
	}
	name := []rune(monitorName + " maintenance")
	if len(name) > 100 {
		name = append(name[:100-len(" maintenance")], []rune(" maintenance")...)
	}
	return s.Create(ctx, orgID, Input{Name: string(name), StartsAt: time.Now(), DurationMinutes: minutes, Repeat: RepeatNone,
		MonitorIDs: []uuid.UUID{monitorID}})
}

// EndFor ends now every active one-off scheduled window that covers only this monitor, by setting ended_at (they stay listed as ended).
// Windows shared with other monitors, repeating windows and deploys are left alone. ErrNothingToEnd when there was none.
func (s *Service) EndFor(ctx context.Context, orgID, monitorID uuid.UUID) ([]Ended, error) {
	rows, err := s.pool.Query(ctx, `UPDATE maintenance_windows w SET ended_at = now()
		WHERE w.organization_id = $1 AND w.kind = 'scheduled' AND w.repeat = 'none' AND NOT w.all_monitors AND maintenance_window_active(w, now())
			AND (SELECT array_agg(wm.monitor_id) FROM maintenance_window_monitors wm WHERE wm.window_id = w.id) = ARRAY[$2::uuid]
		RETURNING w.id, w.name`, orgID, monitorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Ended
	for rows.Next() {
		var e Ended
		if err := rows.Scan(&e.ID, &e.Name); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, ErrNothingToEnd
	}
	return out, nil
}
