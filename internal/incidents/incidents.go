// Package incidents turns confirmed state transitions into incident records and notifications.
package incidents

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hawkeye/internal/baselines"
	"hawkeye/internal/notifications"
	"hawkeye/internal/results"
	"hawkeye/internal/secrets"
)

// Engine implements results.Incidents. Its methods run inside the transaction that records the check result.
type Engine struct {
	// Box seals failure snapshots' body excerpts. Without it (heartbeat-only stores, tools), excerpts are not kept; the rest of the snapshot is.
	Box *secrets.Box
}

// Opened records a confirmed outage and what the confirming check saw (snapshot.go). o.Failures is the length of the current failure streak,
// so the incident starts at the first failed check of the streak rather than at the confirming one.
// At most one incident is open per monitor (partial unique index); a second call is a no-op.
func (e Engine) Opened(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, o results.Outage) error {
	var orgID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT organization_id FROM monitors WHERE id = $1`, monitorID).Scan(&orgID); err != nil {
		return err
	}
	var id uuid.UUID
	var startedAt time.Time
	err := tx.QueryRow(ctx, `INSERT INTO incidents (monitor_id, started_at, cause_category, summary)
		VALUES ($1,
			COALESCE((SELECT min(checked_at) FROM (SELECT checked_at FROM check_results WHERE monitor_id = $1
				ORDER BY checked_at DESC LIMIT $2) s), now()),
			NULLIF($3, ''), NULLIF($4, ''))
		ON CONFLICT (monitor_id) WHERE status = 'open' DO NOTHING
		RETURNING id, started_at`, monitorID, o.Failures, o.Result.ErrorCategory, o.Summary).Scan(&id, &startedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // already open: do not notify twice
	}
	if err != nil {
		return err
	}
	if err := saveSnapshot(ctx, tx, e.Box, id, monitorID, o); err != nil {
		return err
	}
	// What this outage might share with others of the organization's (causekeys.go), for grouped alerts and related outages.
	if err := saveCauseKeys(ctx, tx, orgID, id, monitorID, startedAt, o); err != nil {
		return err
	}
	timing, err := notifications.MonitorTiming(ctx, tx, monitorID)
	if err != nil {
		return err
	}
	// A flapping monitor gets one "flapping" alert instead of an alert for every outage (flap.go).
	if flapping, err := flapOutage(ctx, tx, orgID, monitorID, id, timing); flapping || err != nil {
		return err
	}
	// An AI analysis of the snapshot, for organizations that turned it on (internal/incidentanalysis runs it). Not for a flapping monitor's
	// outages, which would use up the month's analyses on one unsteady site.
	if _, err := tx.Exec(ctx, `INSERT INTO incident_analyses (incident_id, organization_id)
		SELECT $1, o.id FROM organizations o
		WHERE o.id = $2 AND o.ai_analysis_enabled AND EXISTS (SELECT 1 FROM incident_snapshots WHERE incident_id = $1)`, id, orgID); err != nil {
		return err
	}
	// The alert waits for the monitor's alert delay (counted from the first failed check) and for the end of its quiet hours.
	_, err = notifications.Enqueue(ctx, tx, orgID, monitorID, id, notifications.EventOutage, timing.OutageAt(time.Now(), startedAt))
	return err
}

// CertificateExpiring queues the certificate-expiry warning for a monitor's organization (see checks.SSLBuckets).
func (Engine) CertificateExpiring(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, expiresAt time.Time, bucket int) error {
	var orgID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT organization_id FROM monitors WHERE id = $1`, monitorID).Scan(&orgID); err != nil {
		return err
	}
	timing, err := notifications.MonitorTiming(ctx, tx, monitorID)
	if err != nil {
		return err
	}
	_, err = notifications.EnqueueSSL(ctx, tx, orgID, monitorID, expiresAt, bucket, timing.At(time.Now()))
	return err
}

// Resolved closes the monitor's open incident, if any, and enqueues recovery notifications. An outage alert still held (alert delay or quiet hours)
// is canceled instead, and its destinations get no recovery alert. successes is the length of the current success streak; the incident ends at its
// first check.
func (Engine) Resolved(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, successes int) error {
	var id, orgID uuid.UUID
	var paused bool
	err := tx.QueryRow(ctx, `UPDATE incidents i SET status = 'resolved',
			resolved_at = GREATEST(i.started_at, COALESCE(
				(SELECT min(checked_at) FROM (SELECT checked_at FROM check_results WHERE monitor_id = $1
					ORDER BY checked_at DESC LIMIT $2) s), now()))
		FROM monitors m
		WHERE i.monitor_id = $1 AND i.status = 'open' AND m.id = i.monitor_id
		RETURNING i.id, m.organization_id, i.alerts_paused`, monitorID, successes).Scan(&id, &orgID, &paused)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if paused {
		return nil // an outage of a flapping monitor: nobody was told it went down, so nobody is told it's back (the episode's alerts cover it)
	}
	if err := notifications.CancelHeldOutage(ctx, tx, id); err != nil {
		return err
	}
	timing, err := notifications.MonitorTiming(ctx, tx, monitorID)
	if err != nil {
		return err
	}
	_, err = notifications.Enqueue(ctx, tx, orgID, monitorID, id, notifications.EventRecovery, timing.At(time.Now()))
	return err
}

// StoppedForPlan resolves the open incidents of monitors the scheduler has stopped checking because the plan no longer includes TCP monitors,
// and records why (stopped_reason 'plan', shown to the team only: a status page would tell visitors about the customer's plan). Nobody is told
// they recovered: they are no longer checked, so nothing says they did. Outage alerts still held (alert delay or quiet hours) are canceled too.
// Two statements however many monitors, so a scheduler tick stays a fixed number of statements.
func (Engine) StoppedForPlan(ctx context.Context, tx pgx.Tx, monitorIDs []uuid.UUID) error {
	if len(monitorIDs) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `UPDATE incidents SET status = 'resolved', resolved_at = GREATEST(started_at, now()), stopped_reason = 'plan'
		WHERE monitor_id = ANY($1) AND status = 'open' RETURNING id`, monitorIDs)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil || len(ids) == 0 {
		return err
	}
	return notifications.CancelHeldOutages(ctx, tx, ids)
}

// SlowStarted opens a slowdown for a monitor whose responses have stayed above its limit, and queues the slow-response alerts. At most one
// slowdown is open per monitor (partial unique index); a second call is a no-op. A "slower than usual" slowdown freezes the monitor's baseline,
// so the slow responses aren't learned as usual while it lasts.
func (Engine) SlowStarted(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, s results.SlowStart) error {
	// What got slower, compared with the past week: said in the alert and on the monitor's page.
	var cause string
	if s.Timings != nil {
		usual, err := usualTimings(ctx, tx, monitorID, s.At)
		if err != nil {
			return err
		}
		cause = SlowCause(s.Timings, usual)
	}
	var p50, p90 *int
	if s.Kind == results.SlowKindUsual {
		p50, p90 = &s.UsualP50Ms, &s.UsualP90Ms
	}
	var id, orgID uuid.UUID
	err := tx.QueryRow(ctx, `INSERT INTO slowdowns (monitor_id, started_at, threshold_ms, peak_ms, cause, kind, usual_p50_ms, usual_p90_ms)
		SELECT id, $2, $3, $4, NULLIF($5, ''), $6, $7, $8 FROM monitors WHERE id = $1
		ON CONFLICT (monitor_id) WHERE status = 'open' DO NOTHING
		RETURNING id, (SELECT organization_id FROM monitors WHERE id = $1)`, monitorID, s.At, s.ThresholdMs, s.ResponseMs, cause, s.Kind, p50, p90).
		Scan(&id, &orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // already open: do not notify twice
	}
	if err != nil {
		return err
	}
	if s.Kind == results.SlowKindUsual {
		if _, err := baselines.Freeze(ctx, tx, monitorID); err != nil {
			return err
		}
	}
	// A slowdown is already confirmed by several slow checks in a row, so the alert delay does not apply; quiet hours do.
	timing, err := notifications.MonitorTiming(ctx, tx, monitorID)
	if err != nil {
		return err
	}
	_, err = notifications.EnqueueSlowdown(ctx, tx, orgID, monitorID, id, notifications.EventSlow, timing.At(time.Now()))
	return err
}

// SlowEnded closes the monitor's open slowdown, if any, and queues the "back to normal" alerts (or cancels a slow alert still held in quiet hours).
// reason is results.SlowEndRecovered or, for a "slower than usual" slowdown open for baselines.NewNormalAfter, results.SlowEndNewNormal: then the
// range the monitor's responses now have is recorded for the alert, and its baseline learns again from the last few days. A "slower than usual"
// slowdown that recovered unfreezes the baseline.
func (Engine) SlowEnded(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, at time.Time, reason string) error {
	var id, orgID uuid.UUID
	var kind string
	err := tx.QueryRow(ctx, `UPDATE slowdowns sd SET status = 'resolved', resolved_at = GREATEST(sd.started_at, $2), ended_reason = $3
		FROM monitors m WHERE sd.monitor_id = $1 AND sd.status = 'open' AND m.id = sd.monitor_id
		RETURNING sd.id, m.organization_id, sd.kind`, monitorID, at, reason).Scan(&id, &orgID, &kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if kind == results.SlowKindUsual {
		switch reason {
		case results.SlowEndNewNormal:
			p50, p90, ok, err := baselines.Recent(ctx, tx, monitorID, at.Add(-baselines.RelearnWindow), at)
			if err != nil {
				return err
			}
			if ok {
				if _, err := tx.Exec(ctx, `UPDATE slowdowns SET new_p50_ms = $2, new_p90_ms = $3 WHERE id = $1`, id, p50, p90); err != nil {
					return err
				}
			}
			if err := baselines.Relearn(ctx, tx, monitorID, at); err != nil {
				return err
			}
		default:
			if err := baselines.Unfreeze(ctx, tx, monitorID); err != nil {
				return err
			}
		}
	}
	if err := notifications.CancelHeldSlow(ctx, tx, id); err != nil {
		return err
	}
	timing, err := notifications.MonitorTiming(ctx, tx, monitorID)
	if err != nil {
		return err
	}
	_, err = notifications.EnqueueSlowdown(ctx, tx, orgID, monitorID, id, notifications.EventSlowRecovery, timing.At(time.Now()))
	return err
}

// Incident is the API representation of an incident.
type Incident struct {
	ID              uuid.UUID  `json:"id"`
	MonitorID       uuid.UUID  `json:"monitor_id"`
	MonitorName     string     `json:"monitor_name"`
	StartedAt       time.Time  `json:"started_at"`
	ResolvedAt      *time.Time `json:"resolved_at"`
	Status          string     `json:"status"`
	CauseCategory   *string    `json:"cause_category"`
	Summary         *string    `json:"summary"`
	DurationSeconds int64      `json:"duration_seconds"` // so far, while the incident is open
	UpdateCount     int        `json:"update_count"`     // notes posted on it (updates.go)
	// Flapping: the monitor was flapping when this outage began. AlertsPaused: so its own outage and recovery alerts were not sent (the
	// "flapping" alert covered it); false again if the monitor then stayed down and the outage was alerted.
	Flapping     bool `json:"flapping"`
	AlertsPaused bool `json:"alerts_paused"`
	// HasSnapshot: what HawkEye saw when the outage was confirmed is kept (GET /incidents/:id/snapshot).
	HasSnapshot bool `json:"has_snapshot"`
	// HasAnalysis: an AI analysis was asked for, written or tried (GET /incidents/:id/analysis).
	HasAnalysis bool `json:"has_analysis"`
	// StoppedReason is "plan" when HawkEye closed the incident because it stopped checking the monitor (the plan no longer includes TCP
	// monitors), null otherwise. For the team only: status pages never show it.
	StoppedReason *string `json:"stopped_reason"`
	// RelatedCount is how many of the organization's other outages share a cause with it and started within 30 minutes of it
	// (GET /incidents/:id/related).
	RelatedCount int `json:"related_count"`
	// BeforeStatsReset: it was resolved before its monitor's stats were reset, so the monitor's page, status pages and client links no longer
	// count it. The organization's incident list keeps it.
	BeforeStatsReset bool `json:"before_stats_reset"`
}
