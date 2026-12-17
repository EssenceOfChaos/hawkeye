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
	"hawkeye/internal/results"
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

func usualStart(at time.Time) results.SlowStart {
	return results.SlowStart{Kind: results.SlowKindUsual, ThresholdMs: 630, ResponseMs: 2400, UsualP50Ms: 180, UsualP90Ms: 420, At: at}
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
		return incidents.Engine{}.SlowEnded(t.Context(), tx, e.monitor, time.Now().UTC(), results.SlowEndRecovered)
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
		return incidents.Engine{}.SlowEnded(t.Context(), tx, e.monitor, now, results.SlowEndNewNormal)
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
		return incidents.Engine{}.SlowEnded(t.Context(), tx, other, now, results.SlowEndNewNormal)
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
		return incidents.Engine{}.SlowStarted(t.Context(), tx, e.monitor, results.SlowStart{Kind: results.SlowKindThreshold, ThresholdMs: 1000, ResponseMs: 2500, At: at})
	})
	e.inTx(t, func(tx pgx.Tx) error {
		return incidents.Engine{}.SlowEnded(t.Context(), tx, e.monitor, time.Now().UTC(), results.SlowEndRecovered)
	})
	if n := e.count(t, `SELECT count(*) FROM slowdowns WHERE kind = 'threshold' AND ended_reason = 'recovered' AND usual_p50_ms IS NULL`); n != 1 {
		t.Fatal("a threshold slowdown, ended as recovered, with no usual range")
	}
	if st, due, _ := e.baselineState(t, e.monitor); st != "ready" || due {
		t.Fatalf("baseline %s (due %v): a threshold slowdown says nothing about it", st, due)
	}
}

// usualOn turns "slower than usual" alerts on for the monitor, confirmed by 5 checks in a row, with a ready baseline: usually 180 to 420 ms, limit
// 630 ms, at every hour.
func (e *env) usualOn(t *testing.T, monitor uuid.UUID) {
	t.Helper()
	if _, err := e.pool.Exec(t.Context(), `UPDATE monitors SET slow_usual = true, slow_checks = 5 WHERE id = $1`, monitor); err != nil {
		t.Fatal(err)
	}
	e.baseline(t, monitor, "ready", 180, 420, 630)
}

func TestSlowerThanUsualOpensAndClosesAUsualSlowdown(t *testing.T) {
	e := newEnv(t, 5)
	e.recipient(t, "ops@example.com", true, true)
	e.usualOn(t, e.monitor)
	for range 4 {
		if o := e.timed(t, e.store, e.monitor, "", 900); o.Speed != checks.NoSpeedChange {
			t.Fatalf("%v before the fifth slow check", o.Speed)
		}
	}
	if o := e.timed(t, e.store, e.monitor, "", 900); o.Speed != checks.BecameSlow {
		t.Fatalf("%v at the fifth", o.Speed)
	}
	if n := e.count(t, `SELECT count(*) FROM slowdowns WHERE status = 'open' AND kind = 'usual' AND threshold_ms = 630 AND usual_p50_ms = 180
		AND usual_p90_ms = 420`); n != 1 || e.slowAlerts(t, "slow") != 1 {
		t.Fatal("one open usual slowdown, one alert")
	}
	if st, _, _ := e.baselineState(t, e.monitor); st != "frozen" {
		t.Fatalf("baseline %s while slow", st)
	}
	for i := range 5 {
		o := e.timed(t, e.store, e.monitor, "", 300)
		if want := map[bool]checks.SpeedTransition{false: checks.NoSpeedChange, true: checks.BackToNormal}[i == 4]; o.Speed != want {
			t.Fatalf("quick check %d: %v", i, o.Speed)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM slowdowns WHERE status = 'resolved' AND ended_reason = 'recovered'`); n != 1 || e.slowAlerts(t, "slow_recovery") != 1 {
		t.Fatal("it recovers once")
	}
}

func TestALearningBaselineNeverAlerts(t *testing.T) {
	e := newEnv(t, 5)
	e.usualOn(t, e.monitor)
	e.pool.Exec(t.Context(), `UPDATE monitor_baselines SET status = 'learning' WHERE monitor_id = $1`, e.monitor)
	for range 10 {
		if o := e.timed(t, e.store, e.monitor, "", 5000); o.Speed != checks.NoSpeedChange {
			t.Fatalf("learning: %v", o.Speed)
		}
	}
	if e.count(t, `SELECT count(*) FROM slowdowns`) != 0 {
		t.Fatal("no slowdown while learning")
	}

	// A usual slowdown is open when the baseline stops being usable (learning again, or gone): no error, nothing changes, nobody is alerted.
	for _, gone := range []bool{false, true} {
		e := newEnv(t, 5)
		e.usualOn(t, e.monitor)
		for range 5 {
			e.timed(t, e.store, e.monitor, "", 900)
		}
		if gone {
			e.pool.Exec(t.Context(), `DELETE FROM monitor_baselines WHERE monitor_id = $1`, e.monitor)
		} else {
			e.pool.Exec(t.Context(), `UPDATE monitor_baselines SET status = 'learning' WHERE monitor_id = $1`, e.monitor)
		}
		for _, ms := range []int{900, 300, 300, 300, 300, 300, 300, 900, 900, 900} {
			if o := e.timed(t, e.store, e.monitor, "", ms); o.Speed != checks.NoSpeedChange {
				t.Fatalf("gone %v: %v", gone, o.Speed)
			}
		}
		if n := e.count(t, `SELECT count(*) FROM slowdowns WHERE status = 'open'`); n != 1 {
			t.Fatalf("gone %v: the slowdown is left as it was, got %d open", gone, n)
		}
	}
}

func TestSlowerThanUsualIsOffWithoutTheSetting(t *testing.T) {
	e := newEnv(t, 5)
	e.baseline(t, e.monitor, "ready", 180, 420, 630)
	for range 10 {
		e.timed(t, e.store, e.monitor, "", 5000)
	}
	if e.count(t, `SELECT count(*) FROM slowdowns`) != 0 {
		t.Fatal("a baseline alone doesn't alert")
	}
}

func TestEachCheckUsesItsHoursLimit(t *testing.T) {
	e := newEnv(t, 5)
	e.usualOn(t, e.monitor)
	// Checks 1 and 2 finish before the hour, 3 to 5 after it, where the limit is 5,000 ms.
	boundary := e.clock.Truncate(time.Hour)
	e.clock = boundary.Add(-150 * time.Second)
	e.pool.Exec(t.Context(), `UPDATE monitor_baselines SET limit_ms[$2] = 5000 WHERE monitor_id = $1`, e.monitor, boundary.UTC().Hour()+1)
	for range 5 {
		if o := e.timed(t, e.store, e.monitor, "", 900); o.Speed != checks.NoSpeedChange {
			t.Fatalf("900 ms is under the next hour's 5,000 ms: %v", o.Speed)
		}
	}
	// With 630 ms at every hour, five slow checks across the hour open a slowdown.
	e.baseline(t, e.monitor, "ready", 180, 420, 630)
	boundary = e.clock.Truncate(time.Hour).Add(time.Hour)
	e.clock = boundary.Add(-150 * time.Second)
	var last checks.SpeedTransition
	for range 5 {
		last = e.timed(t, e.store, e.monitor, "", 900).Speed
	}
	if last != checks.BecameSlow {
		t.Fatalf("%v", last)
	}
}

func TestSlowerThanUsualNeedsAMajorityOfLocations(t *testing.T) {
	r := newRegional(t, "pro")
	m := r.monitor(t, "us", "eu", "ap")
	r.e.usualOn(t, m)
	for range 10 {
		for region, ms := range map[string]int{"us": 200, "eu": 300, "ap": 5000} {
			if o := r.e.timed(t, r.store, m, region, ms); o.Speed != checks.NoSpeedChange {
				t.Fatalf("Asia alone: %v", o.Speed)
			}
		}
	}
	var last checks.SpeedTransition
	for range 5 {
		for region, ms := range map[string]int{"us": 200, "eu": 3000, "ap": 5000} {
			if o := r.e.timed(t, r.store, m, region, ms); o.Speed != checks.NoSpeedChange {
				last = o.Speed
			}
		}
	}
	if last != checks.BecameSlow || r.e.count(t, `SELECT count(*) FROM slowdowns WHERE monitor_id = $1 AND kind = 'usual' AND status = 'open'`, m) != 1 {
		t.Fatalf("two of three locations slow: %v", last)
	}
}

func TestAWeekSlowerBecomesTheNewNormal(t *testing.T) {
	e := newEnv(t, 5)
	e.recipient(t, "ops@example.com", true, true)
	e.usualOn(t, e.monitor)
	for range 5 {
		e.timed(t, e.store, e.monitor, "", 900)
	}
	e.pool.Exec(t.Context(), `UPDATE slowdowns SET started_at = started_at - interval '8 days'`)
	// Down in between: failed checks say nothing about speed.
	e.result(t, e.monitor, false)
	e.result(t, e.monitor, false)
	if o := e.timed(t, e.store, e.monitor, "", 900); o.Speed != checks.NewNormal {
		t.Fatalf("%v", o.Speed)
	}
	if n := e.count(t, `SELECT count(*) FROM slowdowns WHERE status = 'resolved' AND ended_reason = 'new_normal'`); n != 1 || e.slowAlerts(t, "slow_recovery") != 1 {
		t.Fatal("it closes once as the new normal, with one alert")
	}
	if st, _, _ := e.baselineState(t, e.monitor); st != "learning" {
		t.Fatalf("baseline %s: it learns again", st)
	}
	if n := e.count(t, `SELECT count(*) FROM monitors WHERE id = $1 AND slow_streak = 0 AND normal_streak = 0`, e.monitor); n != 1 {
		t.Fatal("the streaks start over")
	}
	if o := e.timed(t, e.store, e.monitor, "", 900); o.Speed != checks.NoSpeedChange {
		t.Fatalf("learning again: %v", o.Speed)
	}
}

// A week after a usual slowdown opened, a quick response is a recovery under way, not the new normal: "still slower" is what makes it usual.
func TestAQuickResponseAfterAWeekIsNotTheNewNormal(t *testing.T) {
	e := newEnv(t, 5)
	e.recipient(t, "ops@example.com", true, true)
	e.usualOn(t, e.monitor)
	for range 5 {
		e.timed(t, e.store, e.monitor, "", 900)
	}
	e.pool.Exec(t.Context(), `UPDATE slowdowns SET started_at = started_at - interval '8 days'`)
	for i := range 5 {
		o := e.timed(t, e.store, e.monitor, "", 150)
		if want := map[bool]checks.SpeedTransition{false: checks.NoSpeedChange, true: checks.BackToNormal}[i == 4]; o.Speed != want {
			t.Fatalf("quick check %d: %v", i, o.Speed)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM slowdowns WHERE ended_reason = 'recovered'`); n != 1 {
		t.Fatal("it recovers, it doesn't become the new normal")
	}
	if st, _, _ := e.baselineState(t, e.monitor); st != "ready" {
		t.Fatalf("baseline %s: unfrozen, not relearned", st)
	}
}
