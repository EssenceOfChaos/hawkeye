package notifications

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// AnnounceOpenOutages queues the outage alert of every outage still going on, for destinations that have only just started receiving alerts (their
// address was verified a moment ago). Without it a site that went down first is never announced to them. It follows the rules of an outage confirmed
// now: routing, the alert delay and quiet hours apply, and it says nothing about a flapping or paused monitor or one in maintenance. Call it in the
// transaction that verifies the address. Calling it again changes nothing.
func AnnounceOpenOutages(ctx context.Context, tx pgx.Tx, settingIDs []uuid.UUID) error {
	if len(settingIDs) == 0 {
		return nil
	}
	type outage struct {
		id, monitor, org uuid.UUID
		startedAt        time.Time
	}
	// The lock makes a recovery being recorded right now wait, so it sees these alerts and follows them with its own.
	rows, err := tx.Query(ctx, `SELECT i.id, m.id, m.organization_id, i.started_at FROM incidents i JOIN monitors m ON m.id = i.monitor_id
		WHERE m.organization_id IN (SELECT organization_id FROM notification_settings WHERE id = ANY($1))
			AND i.status = 'open' AND NOT i.alerts_paused AND m.enabled AND NOT m.plan_paused AND m.deleted_at IS NULL
			AND NOT in_maintenance(m.organization_id, m.id, now())
		ORDER BY i.started_at, i.id FOR SHARE OF i`, settingIDs)
	if err != nil {
		return err
	}
	open, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (o outage, err error) {
		return o, r.Scan(&o.id, &o.monitor, &o.org, &o.startedAt)
	})
	if err != nil {
		return err
	}
	for _, o := range open {
		timing, err := MonitorTiming(ctx, tx, o.monitor)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, routedRecipients+`
			INSERT INTO notification_deliveries (incident_id, notification_setting_id, event_type, next_attempt_at)
			SELECT $3, r.id, $4, COALESCE($5, now()) FROM recipients r WHERE r.id = ANY($6)
			ON CONFLICT (incident_id, notification_setting_id, event_type) WHERE incident_id IS NOT NULL DO NOTHING`,
			o.org, o.monitor, o.id, EventOutage, hold(timing.OutageAt(time.Now(), o.startedAt)), settingIDs); err != nil {
			return err
		}
	}
	return nil
}
