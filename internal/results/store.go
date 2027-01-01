package results

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/baselines"
	"hawkeye/internal/checks"
	"hawkeye/internal/plans"
	"hawkeye/internal/regions"
)

// ErrDiscarded means the monitor was deleted or paused while its check ran, so the result was dropped.
var ErrDiscarded = errors.New("monitor no longer active; result discarded")

// Outcome describes what recording a result changed.
type Outcome struct {
	Before, After checks.State
	Transition    checks.Transition
	Speed         checks.SpeedTransition // a confirmed slowdown or return to normal speed (monitors with a slow-response threshold)
	// Recheck asks the caller to check the monitor again from the same location after RecheckAfter: the result was a first failure of a
	// healthy monitor, or a first success of a down one (wantRecheck).
	Recheck bool
	// RecheckAfter is the monitor's re-check delay: the store's, or less for a monitor checked every 30 seconds or faster (recheckDelay).
	RecheckAfter time.Duration
}

// Outage is a confirmed outage, as Incidents.Opened receives it.
type Outage struct {
	Failures int           // the current failure streak
	Summary  string        // the result's summary, with where it was seen from and how it was confirmed
	Result   checks.Result // the confirming check, for the failure snapshot (Facts, FailedStep, Excerpt)
	Region   string        // where the confirming check ran
	// Locations is what each of a multi-location monitor's locations last saw; nil with one location.
	Locations []LocationState
}

// LocationState is one location's latest verdict, for a failure snapshot.
type LocationState struct {
	Region    string    `json:"region"`
	Name      string    `json:"name"` // the city, such as "Amsterdam"
	Status    string    `json:"status"`
	Error     string    `json:"error,omitempty"` // the latest failure's summary while the location is failing
	CheckedAt time.Time `json:"checked_at"`
}

// Incidents reacts to confirmed state changes inside the transaction that records the result, so a
// status change, its incident and its queued notifications commit together or not at all.
type Incidents interface {
	// Opened is called when an outage is confirmed.
	Opened(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, o Outage) error
	// Resolved is called when a monitor becomes healthy again; successes is the current success streak.
	Resolved(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, successes int) error
	// CertificateExpiring is called once per certificate and warning bucket (30, 14, 7, 1 days, or 0 when expired) as the monitor's certificate
	// approaches its expiry. It queues the warning emails.
	CertificateExpiring(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, expiresAt time.Time, bucket int) error
	// SlowStarted is called when successful checks have stayed above the monitor's response-time limit for the required number of checks.
	SlowStarted(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, s SlowStart) error
	// SlowEnded is called when they have then stayed at or under it for as long (reason SlowEndRecovered), or when a "slower than usual" slowdown
	// has lasted NewNormalAfter (SlowEndNewNormal).
	SlowEnded(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, at time.Time, reason string) error
	// DNSChanged is called when most of a DNS monitor's locations have confirmed a change of its record (before and after, normalized).
	DNSChanged(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, recordType string, before, after []string, at time.Time) error
	// DNSChangeReverted is called when, with a change open, every location sees its old answers again.
	DNSChangeReverted(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, at time.Time) error
}

// The modes a slowdown can be opened in (slowdowns.kind): over the monitor's own threshold, or over the limit its baseline learned for the hour.
const (
	SlowKindThreshold = "threshold"
	SlowKindUsual     = "usual"
)

// How a slowdown ended (slowdowns.ended_reason): back under the limit, or still slower than usual after a week, so that is now usual.
const (
	SlowEndRecovered = "recovered"
	SlowEndNewNormal = "new_normal"
)

// SlowStart is what opening a slowdown records.
type SlowStart struct {
	Kind                    string          // SlowKindThreshold or SlowKindUsual
	ThresholdMs, ResponseMs int             // the limit that applied, and the confirming check's response time
	UsualP50Ms, UsualP90Ms  int             // the hour's usual range; 0 for SlowKindThreshold
	Timings                 *checks.Timings // the confirming check's breakdown (nil when it has none), for explaining what got slower
	At                      time.Time
}

// speedSettings is a monitor's slow-response configuration and state, read with the monitor row.
type speedSettings struct {
	thresholdMs *int // nil: slow-response alerts are off (or "slower than usual" while the baseline is learning)
	checks      int
	state       checks.SlowState // Slow is true while a slowdown is open
	// "Slower than usual": thresholdMs is the limit the baseline learned for the result's UTC hour, p50 and p90 that hour's usual range.
	usual     bool
	p50, p90  int
	openKind  *string    // the open slowdown's kind (nil: none open)
	openSince *time.Time // and when it started
}

// usualHourSQL is the 1-based index, in a baseline's 24 hourly values, of the UTC hour of the result's time ($2).
const usualHourSQL = `extract(hour from $2::timestamptz AT TIME ZONE 'UTC')::int + 1`

// start is what a slowdown opened by this response records.
func (sp *speedSettings) start(responseMs int, timings *checks.Timings, at time.Time) SlowStart {
	st := SlowStart{Kind: SlowKindThreshold, ThresholdMs: *sp.thresholdMs, ResponseMs: responseMs, Timings: timings, At: at}
	if sp.usual {
		st.Kind, st.UsualP50Ms, st.UsualP90Ms = SlowKindUsual, sp.p50, sp.p90
	}
	return st
}

// usualSpeed reads "slower than usual" settings into sp: with the setting on, the baseline's limit for the hour is the threshold while the baseline
// is ready or frozen; while it is learning (or missing), the alerts are off.
func (sp *speedSettings) usualSpeed(on bool, status *string, limit, p50, p90 *int) {
	if !on {
		return
	}
	sp.thresholdMs = nil
	if status == nil || *status != "ready" && *status != "frozen" || limit == nil || p50 == nil || p90 == nil {
		return
	}
	sp.thresholdMs, sp.usual, sp.p50, sp.p90 = limit, true, *p50, *p90
}

// newNormal reports whether a result shows an open "slower than usual" slowdown still slower after baselines.NewNormalAfter. A quicker response
// is a recovery under way (or the first success after the monitor was down or paused), not the new normal: it is counted as usual.
func (sp *speedSettings) newNormal(at time.Time, responseMs int) bool {
	return sp.usual && sp.openKind != nil && *sp.openKind == SlowKindUsual && sp.openSince != nil && at.Sub(*sp.openSince) >= baselines.NewNormalAfter &&
		responseMs > *sp.thresholdMs
}

type Store struct {
	pool       *pgxpool.Pool
	thresholds checks.Thresholds
	incidents  Incidents // optional
	regions    regions.Set
	recheck    time.Duration // delay before an immediate re-check after a first failure; 0: no re-checks
}

func NewStore(pool *pgxpool.Pool, th checks.Thresholds, inc Incidents) *Store {
	return &Store{pool: pool, thresholds: th.Normalized(), incidents: inc, regions: regions.Default()}
}

// WithRegions sets the installation's regions (the default is a single "primary" region).
func (s *Store) WithRegions(r regions.Set) *Store {
	s.regions = r
	return s
}

// WithRecheck turns on immediate re-checks: a first failure of a healthy monitor, or a first success of a down one, asks for another check from
// the same location after delay (Outcome.Recheck), or less for a 30-second monitor (Outcome.RecheckAfter), instead of waiting a whole interval
// to confirm it. 0 turns them off.
func (s *Store) WithRecheck(delay time.Duration) *Store {
	s.recheck = delay
	return s
}

// Record persists a result and updates the monitor's counters and status in one transaction. The monitor
// row is locked, so concurrent results for one monitor are applied one at a time.
//
// The lock is FOR NO KEY UPDATE, not FOR UPDATE: it still serializes results (and monitor edits and deletes still wait for it), but it doesn't
// block other transactions' foreign key checks (KEY SHARE) on the monitor. Saving a status page or creating a maintenance window locks the
// organization and then needs KEY SHARE on its monitors.
//
// Recording writes the monitor row exactly once. PostgreSQL re-checks a row's foreign keys on its second update in a transaction, taking KEY SHARE on
// the organization, so a second update here (it used to write the certificate and the speed streaks separately) waited for any status page save
// in progress, and with FOR UPDATE the two deadlocked (TestRecordingACheckDoesNotWaitForAStatusPageSave). Heartbeat callers still update the row
// themselves in the same transaction, so they must lock it FOR NO KEY UPDATE too.
func (s *Store) Record(ctx context.Context, monitorID uuid.UUID, r checks.Result) (Outcome, error) {
	var out Outcome
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		out, err = s.RecordTx(ctx, tx, monitorID, r)
		return err
	})
	return out, err
}

// RecordTx is Record inside the caller's transaction, for callers that change the monitor row in the same transaction (heartbeat pings and missed
// deadlines). ErrDiscarded leaves the transaction usable.
func (s *Store) RecordTx(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, r checks.Result) (Outcome, error) {
	var out Outcome
	err := func() error {
		region := r.Region
		if region == "" {
			region = s.regions.Primary()
		}
		var enabled, maintenance bool
		var orgID uuid.UUID
		var chosen []string
		var private bool // the monitor runs from private locations (chosen may then be empty: none is online)
		var speed speedSettings
		var rf recheckFacts
		var untilNext float64
		var interval int // as stored; the plan may raise it (see the re-check delay below)
		var dns dnsSettings
		var lastGoodFP string
		var cert certNotified
		var usualOn bool
		var baselineStatus *string
		var usualLimit, usualP50, usualP90 *int
		// Heartbeats are pinged, not checked, so there is nothing to re-check. readOnly: the monitor's own request, and for a multi-step check every
		// step's (a GraphQL query is read-only whatever its method). A DNS monitor's method column is the GET default.
		err := tx.QueryRow(ctx, `SELECT current_status, consecutive_failures, consecutive_successes, enabled AND NOT plan_paused, in_maintenance(organization_id, id, $2), organization_id, `+chosenRegionsSQL+`,
				slow_threshold_ms, slow_checks, slow_streak, normal_streak, EXISTS (SELECT 1 FROM slowdowns WHERE monitor_id = monitors.id AND status = 'open'),
				CASE WHEN kind = 'heartbeat' THEN 'off' ELSE recheck END, NOT `+writesSQL+` AND NOT EXISTS (SELECT 1 FROM monitor_steps WHERE monitor_id = monitors.id AND `+writesSQL+`),
				COALESCE(EXTRACT(EPOCH FROM next_check_at - $2), 0)::float8, check_interval_seconds,
				CASE WHEN kind = 'dns' THEN COALESCE(dns_record_type, '') ELSE '' END, dns_change_alerts, dns_change_strict,
				COALESCE((SELECT fingerprint FROM monitor_last_good WHERE monitor_id = monitors.id AND region = $3), ''),
				ssl_notified_bucket, ssl_notified_for,
				slow_usual, (SELECT kind FROM slowdowns WHERE monitor_id = monitors.id AND status = 'open'),
				(SELECT started_at FROM slowdowns WHERE monitor_id = monitors.id AND status = 'open'),
				(SELECT status FROM monitor_baselines WHERE monitor_id = monitors.id),
				(SELECT limit_ms[`+usualHourSQL+`] FROM monitor_baselines WHERE monitor_id = monitors.id),
				(SELECT p50_ms[`+usualHourSQL+`] FROM monitor_baselines WHERE monitor_id = monitors.id),
				(SELECT p90_ms[`+usualHourSQL+`] FROM monitor_baselines WHERE monitor_id = monitors.id)
			FROM monitors WHERE id = $1 AND deleted_at IS NULL FOR NO KEY UPDATE`, monitorID, r.FinishedAt, region).
			Scan(&out.Before.Status, &out.Before.Failures, &out.Before.Successes, &enabled, &maintenance, &orgID, &chosen, &private,
				&speed.thresholdMs, &speed.checks, &speed.state.SlowStreak, &speed.state.NormalStreak, &speed.state.Slow,
				&rf.setting, &rf.readOnly, &untilNext, &interval, &dns.recordType, &dns.on, &dns.strict, &lastGoodFP,
				&cert.bucket, &cert.forExpiry,
				&usualOn, &speed.openKind, &speed.openSince, &baselineStatus, &usualLimit, &usualP50, &usualP90)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !enabled {
			return ErrDiscarded
		}
		if err != nil {
			return err
		}
		speed.usualSpeed(usualOn, baselineStatus, usualLimit, usualP50, usualP90)

		summary := checks.TruncateSummary(r.ErrorSummary)
		var steps any // NULL unless a workflow run
		if len(r.Steps) > 0 {
			steps = r.Steps
		}
		var tm [5]*int // dns, connect, tls, wait, redirects: NULL without timings
		if t := r.Timings; t != nil {
			tm = [5]*int{&t.DNSMs, &t.ConnectMs, &t.TLSMs, &t.WaitMs, &t.Redirects}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO check_results
			(monitor_id, checked_at, finished_at, success, http_status_code, response_time_ms, error_category, error_summary, in_maintenance, region, steps, trace_id, recheck,
				dns_ms, connect_ms, tls_ms, wait_ms, redirects)
			VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), NULLIF($8, ''), $9, $10, $11, NULLIF($12, ''), $13, $14, $15, $16, $17, $18)`,
			monitorID, r.CheckedAt, r.FinishedAt, r.Success, r.StatusCode, r.ResponseTimeMs, r.ErrorCategory, summary, maintenance, region, steps, r.TraceID, r.Recheck,
			tm[0], tm[1], tm[2], tm[3], tm[4]); err != nil {
			return fmt.Errorf("insert result: %w", err)
		}

		effective, err := s.effectiveRegions(ctx, tx, orgID, chosen, private)
		if err != nil {
			return err
		}
		counts := !maintenance && slices.Contains(effective, region)
		switch {
		case !counts:
			// During maintenance the result is recorded but changes nothing about the monitor's health: no streaks, no status
			// change, no incident, no alert. The state picks up where it left off when the window ends. The same goes for a
			// result from a region the monitor no longer uses (a job that was still running when the regions were edited).
			out.After = out.Before
		case len(effective) == 1:
			out.After, out.Transition = checks.Apply(out.Before, r.Success, s.thresholds)
			rf.locationDown = out.After.Status == checks.StatusDown
		default:
			var down []string
			out.After, out.Transition, down, err = s.applyRegional(ctx, tx, monitorID, region, effective, r, out.Before)
			if err != nil {
				return err
			}
			rf.locationDown = slices.Contains(down, region)
			if out.Transition == checks.WentDown {
				summary = checks.TruncateSummary(fmt.Sprintf("%s (offline from %d of %d locations)", summary, len(down), len(effective)))
			}
		}
		rf.failed, rf.fromRecheck, rf.counts = !r.Success, r.Recheck, counts
		rf.locationFailures, rf.locationSuccesses, rf.monitorDown = out.After.Failures, out.After.Successes, out.Before.Status == checks.StatusDown
		rf.untilNextCheck = time.Duration(untilNext * float64(time.Second))
		every := time.Duration(interval) * time.Second
		if recheckDelay(s.recheck, every) < s.recheck && (rf.locationFailures == 1 || rf.locationSuccesses == 1) {
			// A shorter delay is for monitors their plan lets run that often: one kept at 30 s after a downgrade runs at the plan's minimum.
			// Looked up only for results that may be re-checked.
			p, err := plans.EffectivePlan(ctx, tx, orgID)
			if err != nil {
				return err
			}
			every = max(every, time.Duration(p.MinimumCheckIntervalSeconds)*time.Second)
		}
		out.RecheckAfter = recheckDelay(s.recheck, every)
		out.Recheck = wantRecheck(rf, s.thresholds, out.RecheckAfter)

		// A re-check is an extra sample, not one more interval: it doesn't move the slow-response streaks.
		var streaks *checks.SlowState // the monitor's own new streaks (one location); nil leaves them as they are
		switch speedCounts := counts && !r.Recheck && r.Success && r.ResponseTimeMs != nil; {
		case speedCounts && speed.newNormal(r.FinishedAt, *r.ResponseTimeMs):
			// Still slower than usual after a week: that is the new normal. The slowdown closes, the baseline learns again (SlowEnded), and the
			// streaks start over, here and at every location.
			out.Speed, streaks = checks.NewNormal, &checks.SlowState{}
			if _, err := tx.Exec(ctx, `UPDATE monitor_region_state SET slow = false, slow_streak = 0, normal_streak = 0 WHERE monitor_id = $1`,
				monitorID); err != nil {
				return err
			}
		case speedCounts && speed.thresholdMs != nil:
			if out.Speed, streaks, err = s.recordSpeed(ctx, tx, monitorID, region, effective, *r.ResponseTimeMs, speed); err != nil {
				return err
			}
		}
		certWarn := s.certificate(r, &cert)

		// Everything the result changes on the monitor row, in one UPDATE: each extra update of the row in the transaction writes a whole new
		// copy of it, and has PostgreSQL check its foreign keys again (see Record).
		var slowStreak, normalStreak *int
		if streaks != nil {
			slowStreak, normalStreak = &streaks.SlowStreak, &streaks.NormalStreak
		}
		_, err = tx.Exec(ctx, `UPDATE monitors SET current_status = $2, consecutive_failures = $3, consecutive_successes = $4,
				last_checked_at = $5, last_success_at = CASE WHEN $6 THEN $5 ELSE last_success_at END,
				slow_streak = COALESCE($7, slow_streak), normal_streak = COALESCE($8, normal_streak),
				ssl_expires_at = CASE WHEN $9 THEN $10 ELSE ssl_expires_at END, ssl_checked_at = CASE WHEN $9 THEN $5 ELSE ssl_checked_at END,
				ssl_notified_bucket = CASE WHEN $9 THEN $11 ELSE ssl_notified_bucket END, ssl_notified_for = CASE WHEN $9 THEN $12 ELSE ssl_notified_for END
			WHERE id = $1`, monitorID, out.After.Status, out.After.Failures, out.After.Successes, r.FinishedAt, r.Success,
			slowStreak, normalStreak, cert.seen, cert.expiry, cert.bucket, cert.forExpiry)
		if err != nil {
			return err
		}
		if certWarn != nil {
			if err := s.incidents.CertificateExpiring(ctx, tx, monitorID, cert.expiry, *certWarn); err != nil {
				return fmt.Errorf("queue certificate warning: %w", err)
			}
		}
		// This location's last good response, for "what changed" in a later failure snapshot: written only when it differs.
		if counts && r.Success {
			if facts, fp := lastGood(r); fp != "" && fp != lastGoodFP {
				if _, err := tx.Exec(ctx, `INSERT INTO monitor_last_good (monitor_id, region, facts, fingerprint) VALUES ($1, $2, $3, $4)
					ON CONFLICT (monitor_id, region) DO UPDATE SET facts = EXCLUDED.facts, fingerprint = EXCLUDED.fingerprint, updated_at = now()`,
					monitorID, region, facts, fp); err != nil {
					return err
				}
			}
		}
		// DNS change alerts follow the record's answers, outside maintenance like the streaks (a re-check is an extra look, not one more check in a
		// row). The answers are only kept in the change-alert tables, never with the result.
		if counts && !r.Recheck && dns.on && dns.recordType != "" && len(r.DNSAnswers) > 0 {
			if err := s.recordDNS(ctx, tx, monitorID, region, effective, r.DNSAnswers, dns, r.FinishedAt); err != nil {
				return err
			}
		}
		if s.incidents != nil {
			switch out.Speed {
			case checks.BecameSlow:
				if err := s.incidents.SlowStarted(ctx, tx, monitorID, speed.start(*r.ResponseTimeMs, r.Timings, r.FinishedAt)); err != nil {
					return err
				}
			case checks.BackToNormal:
				if err := s.incidents.SlowEnded(ctx, tx, monitorID, r.FinishedAt, SlowEndRecovered); err != nil {
					return err
				}
			case checks.NewNormal:
				if err := s.incidents.SlowEnded(ctx, tx, monitorID, r.FinishedAt, SlowEndNewNormal); err != nil {
					return err
				}
			}
		}
		if s.incidents == nil || out.Transition == checks.NoTransition && out.After.Status == out.Before.Status {
			return nil
		}
		if out.Transition == checks.WentDown {
			o := Outage{Failures: out.After.Failures, Summary: summary, Result: r, Region: region}
			if len(effective) > 1 {
				if o.Locations, err = s.locations(ctx, tx, monitorID, effective); err != nil {
					return err
				}
			}
			return s.incidents.Opened(ctx, tx, monitorID, o)
		}
		// Any move into "up" closes an open incident. This covers confirmed recovery and also the case where
		// editing a monitor reset its state to "unknown" while an incident was open.
		if out.After.Status == checks.StatusUp && out.Before.Status != checks.StatusUp {
			return s.incidents.Resolved(ctx, tx, monitorID, out.After.Successes)
		}
		return nil
	}()
	return out, err
}

// recordSpeed folds one successful check's response time into the monitor's speed state. With one location the streaks live on the monitor, and
// are returned for the caller to write with the rest of the monitor row; with several, each location keeps its own streaks and verdict (written
// here) and the monitor is slow while a quorum (majority) of its locations are, so one slow location alone never raises an alert. It also keeps
// the open slowdown's slowest response up to date.
func (s *Store) recordSpeed(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, region string, effective []string, ms int, sp speedSettings) (checks.SpeedTransition, *checks.SlowState, error) {
	threshold := *sp.thresholdMs
	if sp.state.Slow && ms > threshold {
		if _, err := tx.Exec(ctx, `UPDATE slowdowns SET peak_ms = GREATEST(peak_ms, $2) WHERE monitor_id = $1 AND status = 'open'`, monitorID, ms); err != nil {
			return checks.NoSpeedChange, nil, err
		}
	}
	if len(effective) == 1 {
		st, t := checks.ApplySpeed(sp.state, ms, threshold, sp.checks)
		return t, &st, nil
	}

	var reg checks.SlowState
	if err := tx.QueryRow(ctx, `SELECT slow, slow_streak, normal_streak FROM monitor_region_state WHERE monitor_id = $1 AND region = $2`,
		monitorID, region).Scan(&reg.Slow, &reg.SlowStreak, &reg.NormalStreak); err != nil {
		return checks.NoSpeedChange, nil, err // the row was written by applyRegional just before
	}
	reg, _ = checks.ApplySpeed(reg, ms, threshold, sp.checks)
	if _, err := tx.Exec(ctx, `UPDATE monitor_region_state SET slow = $3, slow_streak = $4, normal_streak = $5 WHERE monitor_id = $1 AND region = $2`,
		monitorID, region, reg.Slow, reg.SlowStreak, reg.NormalStreak); err != nil {
		return checks.NoSpeedChange, nil, err
	}
	var slowRegions int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM monitor_region_state WHERE monitor_id = $1 AND region = ANY($2) AND slow`,
		monitorID, effective).Scan(&slowRegions); err != nil {
		return checks.NoSpeedChange, nil, err
	}
	slowNow := slowRegions >= regions.Quorum(len(effective))
	switch {
	case slowNow && !sp.state.Slow:
		return checks.BecameSlow, nil, nil
	case !slowNow && sp.state.Slow:
		return checks.BackToNormal, nil, nil
	}
	return checks.NoSpeedChange, nil, nil
}

// PrivateRegionPrefix starts a private location's region code ("pl:<location id>", privatelocations.Region). Results from those locations count
// like any region's, with the same quorum (docs/plan-private-locations.md).
const PrivateRegionPrefix = "pl:"

// LocationOfflineAfter is how long a private location's agent may be silent before the location counts as offline: three missed long polls
// (docs/plan-private-locations.md, "Offline handling"). An agent that is working calls in at least every 25 seconds.
const LocationOfflineAfter = 90 * time.Second

// LocationOnlineSQL is LocationOfflineAfter for queries on private_locations l: the location's agent has called in recently.
const LocationOnlineSQL = `l.last_seen_at > now() - interval '90 seconds'`

// chosenRegionsSQL is where a monitor runs: its private locations' region codes when it has any (a monitor uses those or public regions,
// never both), otherwise its public regions. Only the private locations that count are listed: not deleted, within the plan, and online, so
// an offline location neither holds a quorum up nor leaves the monitor's status stale; the location reporting ($3) always counts. With
// several locations, the monitor's state is decided by those still online (a quorum of what is left).
const chosenRegionsSQL = `CASE WHEN cardinality(private_location_ids) > 0
	THEN ARRAY(SELECT '` + PrivateRegionPrefix + `' || l.id::text FROM private_locations l WHERE l.id = ANY(monitors.private_location_ids)
		AND l.deleted_at IS NULL AND NOT l.over_plan AND (` + LocationOnlineSQL + ` OR '` + PrivateRegionPrefix + `' || l.id::text = $3) ORDER BY 1)
	ELSE regions END, cardinality(private_location_ids) > 0`

// effectiveRegions is where the monitor runs now. The plan's limit is looked up only for monitors that chose several regions. A monitor on
// private locations uses those chosenRegionsSQL listed, possibly none: it never falls back to HawkEye's own regions.
func (s *Store) effectiveRegions(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, chosen []string, private bool) ([]string, error) {
	if private {
		return chosen, nil
	}
	if len(chosen) <= 1 {
		return s.regions.Effective(chosen, 1), nil
	}
	p, err := plans.EffectivePlan(ctx, tx, orgID)
	if err != nil {
		return nil, err
	}
	return s.regions.Effective(chosen, p.MaxRegions), nil
}

// applyRegional folds one region's result into that region's own streak, then decides the monitor's overall state: it is down while at
// least a quorum (majority) of its regions are down, so a problem at one location alone never opens an incident. It returns the new
// overall state (with the reporting region's streaks), the transition, and the regions currently down.
func (s *Store) applyRegional(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, region string, effective []string, r checks.Result, before checks.State) (checks.State, checks.Transition, []string, error) {
	// A location's first result starts from "unknown" (the column's only valid starting value): with the zero State, a first result that failed
	// would have been written with an empty status and rejected by the table's check, so it was never recorded.
	reg := checks.State{Status: checks.StatusUnknown}
	err := tx.QueryRow(ctx, `SELECT status, consecutive_failures, consecutive_successes FROM monitor_region_state
		WHERE monitor_id = $1 AND region = $2`, monitorID, region).Scan(&reg.Status, &reg.Failures, &reg.Successes)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return checks.State{}, checks.NoTransition, nil, err
	}
	reg, _ = checks.Apply(reg, r.Success, s.thresholds)
	if _, err := tx.Exec(ctx, `INSERT INTO monitor_region_state (monitor_id, region, status, consecutive_failures, consecutive_successes, last_checked_at, last_error)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''))
		ON CONFLICT (monitor_id, region) DO UPDATE SET status = EXCLUDED.status, consecutive_failures = EXCLUDED.consecutive_failures,
			consecutive_successes = EXCLUDED.consecutive_successes, last_checked_at = EXCLUDED.last_checked_at, last_error = EXCLUDED.last_error`,
		monitorID, region, reg.Status, reg.Failures, reg.Successes, r.FinishedAt, checks.TruncateSummary(r.ErrorSummary)); err != nil {
		return checks.State{}, checks.NoTransition, nil, err
	}

	rows, err := tx.Query(ctx, `SELECT region, status FROM monitor_region_state WHERE monitor_id = $1 AND region = ANY($2)`, monitorID, effective)
	if err != nil {
		return checks.State{}, checks.NoTransition, nil, err
	}
	defer rows.Close()
	var down []string
	anyUp := false
	for rows.Next() {
		var name, status string
		if err := rows.Scan(&name, &status); err != nil {
			return checks.State{}, checks.NoTransition, nil, err
		}
		switch status {
		case checks.StatusDown:
			down = append(down, name)
		case checks.StatusUp:
			anyUp = true
		}
	}
	if err := rows.Err(); err != nil {
		return checks.State{}, checks.NoTransition, nil, err
	}

	after := checks.State{Status: before.Status, Failures: reg.Failures, Successes: reg.Successes}
	var t checks.Transition
	switch {
	case len(down) >= regions.Quorum(len(effective)):
		after.Status = checks.StatusDown
		if before.Status != checks.StatusDown {
			t = checks.WentDown
		}
	case before.Status == checks.StatusDown:
		after.Status, t = checks.StatusUp, checks.Recovered
	case (before.Status == checks.StatusUnknown || before.Status == "") && anyUp:
		after.Status = checks.StatusUp
	}
	return after, t, down, nil
}

// lastGood is what a successful result keeps as the monitor's last good response, and its fingerprint: the facts for a single request, or every
// step's for a multi-step check. "" when there is nothing to keep (heartbeats, DNS monitors, a step without facts).
func lastGood(r checks.Result) (any, string) {
	if len(r.Steps) == 0 {
		if r.Facts == nil {
			return nil, ""
		}
		return r.Facts, r.Facts.Fingerprint()
	}
	facts := make([]*checks.ResponseFacts, len(r.Steps))
	var fps strings.Builder
	for i, st := range r.Steps {
		if st.Facts == nil {
			return nil, ""
		}
		facts[i] = st.Facts
		fps.WriteString(st.Facts.Fingerprint())
	}
	return facts, fps.String()
}

// LastGoodFor picks, from a stored monitor_last_good value, the facts to compare a failure with: the monitor's own, or the failing step's.
func LastGoodFor(raw []byte, step int) *checks.ResponseFacts {
	if len(raw) == 0 {
		return nil
	}
	if step < 0 {
		var f checks.ResponseFacts
		if json.Unmarshal(raw, &f) != nil {
			return nil
		}
		return &f
	}
	var steps []*checks.ResponseFacts
	if json.Unmarshal(raw, &steps) != nil || step >= len(steps) {
		return nil // the workflow changed since, or a single request became one
	}
	return steps[step]
}

// locations is what each effective location of a multi-location monitor last saw.
func (s *Store) locations(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID, effective []string) ([]LocationState, error) {
	rows, err := tx.Query(ctx, `SELECT region, status, COALESCE(last_error, ''), last_checked_at FROM monitor_region_state
		WHERE monitor_id = $1 AND region = ANY($2) ORDER BY region`, monitorID, effective)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LocationState
	for rows.Next() {
		var l LocationState
		if err := rows.Scan(&l.Region, &l.Status, &l.Error, &l.CheckedAt); err != nil {
			return nil, err
		}
		if l.Status != checks.StatusDown {
			l.Error = ""
		}
		l.Name = s.regions.Name(l.Region)
		out = append(out, l)
	}
	return out, rows.Err()
}

// certNotified is a monitor's certificate warning state: the last warning bucket sent (nil: none) and for which expiry date it was. certificate
// fills in the rest.
type certNotified struct {
	bucket    *int
	forExpiry *time.Time
	seen      bool      // the check saw a certificate: its expiry and the warning state are written
	expiry    time.Time // that certificate's expiry
}

// certificate works out what the check's certificate changes, for the caller to write with the rest of the monitor row: the expiry the check
// saw, and the warning state. It returns the bucket to warn about (30, 14, 7, 1 days, or 0 when expired) when the certificate has entered a new
// one, and nil otherwise. Renewing the certificate (a new expiry date) starts the schedule again. The caller queues the warning in the same
// transaction, so the stored state and the queued warnings commit together.
func (s *Store) certificate(r checks.Result, c *certNotified) *int {
	if r.CertExpiresAt == nil {
		return nil
	}
	c.seen, c.expiry = true, r.CertExpiresAt.UTC().Truncate(time.Second)
	if c.forExpiry == nil || !c.forExpiry.Equal(c.expiry) {
		c.bucket, c.forExpiry = nil, nil // a different certificate: no warning has been sent for it yet
	}
	bucket, warn := checks.SSLBucket(c.expiry, r.FinishedAt)
	if !warn || (c.bucket != nil && bucket >= *c.bucket) || s.incidents == nil {
		return nil
	}
	c.bucket, c.forExpiry = &bucket, &c.expiry
	return &bucket
}
