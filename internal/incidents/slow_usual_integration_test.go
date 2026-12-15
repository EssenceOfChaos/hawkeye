package incidents_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"hawkeye/internal/baselines"
	"hawkeye/internal/checks"
	"hawkeye/internal/incidents"
	"hawkeye/internal/rollups"
)

// baseline gives the monitor a stored baseline with the same usual range and limit at every hour of the day.
func (e *env) baseline(t *testing.T, monitor uuid.UUID, status string, p50, p90, limit int) {
	t.Helper()
	hours := func(v int) []int {
		out := make([]int, 24)
		for i := range out {
			out[i] = v
		}
		return out
	}
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO monitor_baselines (monitor_id, status, computed_at, fingerprint, checks, p50_ms, p90_ms, limit_ms)
		VALUES ($1, $2, now(), 'x', 1000, $3, $4, $5)
		ON CONFLICT (monitor_id) DO UPDATE SET status = EXCLUDED.status, p50_ms = EXCLUDED.p50_ms, p90_ms = EXCLUDED.p90_ms, limit_ms = EXCLUDED.limit_ms`,
		monitor, status, hours(p50), hours(p90), hours(limit)); err != nil {
		t.Fatal(err)
	}
}

// baselineState is the monitor's baseline status, and whether it is due to be computed again at once (Unfreeze and Relearn set computed_at to the
// epoch).
func (e *env) baselineState(t *testing.T, monitor uuid.UUID) (status string, due bool, learnFrom *time.Time) {
	t.Helper()
	if err := e.pool.QueryRow(t.Context(), `SELECT status, computed_at = 'epoch', learn_from FROM monitor_baselines WHERE monitor_id = $1`, monitor).
		Scan(&status, &due, &learnFrom); err != nil {
		t.Fatal(err)
	}
	return status, due, learnFrom
}

// inTx runs f in a committed transaction.
func (e *env) inTx(t *testing.T, f func(tx pgx.Tx) error) {
	t.Helper()
	if err := pgx.BeginFunc(t.Context(), e.pool, f); err != nil {
		t.Fatal(err)
	}
}

func usualStart(at time.Time) checks.SlowStart {
	return checks.SlowStart{Kind: checks.SlowKindUsual, ThresholdMs: 630, ResponseMs: 2400, UsualP50Ms: 180, UsualP90Ms: 420, At: at}
}

func TestBothSlowModesAtOnceAreRefused(t *testing.T) {
	e := newEnv(t, 2)
	_, err := e.pool.Exec(t.Context(), `UPDATE monitors SET slow_usual = true, slow_threshold_ms = 500 WHERE id = $1`, e.monitor)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatalf("one mode at a time: %v", err)
	}
}

func TestAUsualSlowdownRecordsItsRangeAndFreezesTheBaseline(t *testing.T) {
	e := newEnv(t, 2)
	e.recipient(t, "ops@example.com", true, true)
	e.baseline(t, e.monitor, "ready", 180, 420, 630)
	at := time.Now().UTC().Add(-time.Minute)
	e.inTx(t, func(tx pgx.Tx) error {
		return incidents.Engine{}.SlowStarted(t.Context(), tx, e.monitor, usualStart(at))
	})

	if n := e.count(t, `SELECT count(*) FROM slowdowns WHERE monitor_id = $1 AND status = 'open' AND kind = 'usual' AND threshold_ms = 630
		AND peak_ms = 2400 AND usual_p50_ms = 180 AND usual_p90_ms = 420`, e.monitor); n != 1 {
		t.Fatalf("one open usual slowdown with its range, got %d", n)
	}
	if e.slowAlerts(t, "slow") != 1 {
		t.Fatal("one slow alert")
	}
	if st, _, _ := e.baselineState(t, e.monitor); st != "frozen" {
		t.Fatalf("baseline %s: learning slow responses would make them usual", st)
	}

	e.inTx(t, func(tx pgx.Tx) error {
		return incidents.Engine{}.SlowEnded(t.Context(), tx, e.monitor, time.Now().UTC(), checks.SlowEndRecovered)
	})
	if n := e.count(t, `SELECT count(*) FROM slowdowns WHERE status = 'resolved' AND ended_reason = 'recovered'`); n != 1 || e.slowAlerts(t, "slow_recovery") != 1 {
		t.Fatal("it ends as recovered, with one back-to-normal alert")
	}
	if st, due, _ := e.baselineState(t, e.monitor); st != "ready" || !due {
		t.Fatalf("baseline %s (due %v): it learns again at the job's next step", st, due)
	}
}

func TestTheNewNormalRelearnsAndStoresTheNewRange(t *testing.T) {
	e := newEnv(t, 2)
	e.recipient(t, "ops@example.com", true, true)
	e.baseline(t, e.monitor, "ready", 180, 420, 630)
	now := time.Now().UTC()
	// Two days of hourly totals where every check took about 2 s.
	hist := make([]int32, rollups.HistBuckets)
	hist[rollups.Bucket(2000)] = 60
	for h := 1; h <= 48; h++ {
		if _, err := e.pool.Exec(t.Context(), `INSERT INTO check_rollups (monitor_id, hour, in_maintenance, checks, successes, ms_sum, ms_count, ms_max, ms_hist)
			VALUES ($1, date_trunc('hour', $2::timestamptz AT TIME ZONE 'UTC') AT TIME ZONE 'UTC', false, 60, 60, 120000, 60, 2000, $3)`,
			e.monitor, now.Add(-time.Duration(h)*time.Hour), hist); err != nil {
			t.Fatal(err)
		}
	}
	e.inTx(t, func(tx pgx.Tx) error {
		return incidents.Engine{}.SlowStarted(t.Context(), tx, e.monitor, usualStart(now.Add(-8*24*time.Hour)))
	})
	e.inTx(t, func(tx pgx.Tx) error {
		return incidents.Engine{}.SlowEnded(t.Context(), tx, e.monitor, now, checks.SlowEndNewNormal)
	})

	var p50, p90 *int
	if err := e.pool.QueryRow(t.Context(), `SELECT new_p50_ms, new_p90_ms FROM slowdowns WHERE ended_reason = 'new_normal'`).Scan(&p50, &p90); err != nil {
		t.Fatal(err)
	}
	for _, v := range []*int{p50, p90} {
		if v == nil || *v < 1760 || *v > 2240 { // a histogram's percentiles are within about ±12%
			t.Fatalf("new range %v to %v, want about 2,000 ms", p50, p90)
		}
	}
	st, due, from := e.baselineState(t, e.monitor)
	if st != "learning" || !due || from == nil || !from.Equal(now.Add(-baselines.RelearnWindow).Truncate(time.Microsecond)) {
		t.Fatalf("baseline %s due %v from %v: it learns the last days again", st, due, from)
	}
	if e.slowAlerts(t, "slow_recovery") != 1 {
		t.Fatal("one closing alert")
	}

	// Without hourly totals there is no range to tell: both stay empty.
	other := e.newMonitor(t)
	e.baseline(t, other, "ready", 180, 420, 630)
	e.inTx(t, func(tx pgx.Tx) error {
		return incidents.Engine{}.SlowStarted(t.Context(), tx, other, usualStart(now.Add(-8*24*time.Hour)))
	})
	e.inTx(t, func(tx pgx.Tx) error {
		return incidents.Engine{}.SlowEnded(t.Context(), tx, other, now, checks.SlowEndNewNormal)
	})
	if n := e.count(t, `SELECT count(*) FROM slowdowns WHERE monitor_id = $1 AND ended_reason = 'new_normal' AND new_p50_ms IS NULL AND new_p90_ms IS NULL`, other); n != 1 {
		t.Fatal("no range without hourly totals")
	}
}

func TestAThresholdSlowdownLeavesTheBaselineAlone(t *testing.T) {
	e := newEnv(t, 2)
	e.baseline(t, e.monitor, "ready", 180, 420, 630)
	at := time.Now().UTC().Add(-time.Minute)
	e.inTx(t, func(tx pgx.Tx) error {
		return incidents.Engine{}.SlowStarted(t.Context(), tx, e.monitor, checks.SlowStart{Kind: checks.SlowKindThreshold, ThresholdMs: 1000, ResponseMs: 2500, At: at})
	})
	e.inTx(t, func(tx pgx.Tx) error {
		return incidents.Engine{}.SlowEnded(t.Context(), tx, e.monitor, time.Now().UTC(), checks.SlowEndRecovered)
	})
	if n := e.count(t, `SELECT count(*) FROM slowdowns WHERE kind = 'threshold' AND ended_reason = 'recovered' AND usual_p50_ms IS NULL`); n != 1 {
		t.Fatal("a threshold slowdown, ended as recovered, with no usual range")
	}
	if st, due, _ := e.baselineState(t, e.monitor); st != "ready" || due {
		t.Fatalf("baseline %s (due %v): a threshold slowdown says nothing about it", st, due)
	}
}
