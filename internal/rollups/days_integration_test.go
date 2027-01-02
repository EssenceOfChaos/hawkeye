package rollups_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/clientlinks"
	"hawkeye/internal/metrics"
	"hawkeye/internal/plans"
	"hawkeye/internal/reports"
	"hawkeye/internal/rollups"
)

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// daysMatchTheHours fails unless every complete day's total is exactly the sum of its hours, with none missing and none left over.
func daysMatchTheHours(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	const columns = `in_maintenance, checks, successes, ms_sum, ms_count, ms_max, dns_ms_sum, connect_ms_sum, tls_ms_sum, wait_ms_sum, phase_count`
	const hours = `SELECT monitor_id, (hour AT TIME ZONE 'UTC')::date AS day, in_maintenance, sum(checks), sum(successes), sum(ms_sum), sum(ms_count), max(ms_max),
		sum(dns_ms_sum), sum(connect_ms_sum), sum(tls_ms_sum), sum(wait_ms_sum), sum(phase_count)
		FROM check_rollups WHERE (hour AT TIME ZONE 'UTC')::date < (SELECT days_through FROM rollup_state) GROUP BY 1, 2, 3`
	const days = `SELECT monitor_id, day, ` + columns + ` FROM check_rollup_days`
	if n := count(t, pool, `SELECT count(*) FROM ((`+hours+` EXCEPT `+days+`) UNION ALL (`+days+` EXCEPT `+hours+`)) x`); n != 0 {
		t.Errorf("%d days differ from the sum of their hours", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM check_rollup_days`); n == 0 {
		t.Error("no daily totals")
	}
}

func daysThrough(t *testing.T, pool *pgxpool.Pool) time.Time {
	t.Helper()
	var d *time.Time
	if err := pool.QueryRow(t.Context(), `SELECT days_through FROM rollup_state`).Scan(&d); err != nil {
		t.Fatal(err)
	}
	if d == nil {
		return time.Time{}
	}
	return d.UTC()
}

func (f fixture) job(now func() time.Time) *rollups.Job {
	return rollups.NewJob(f.pool, rollups.JobConfig{Now: now}, metrics.New(), quiet)
}

func (f fixture) at() time.Time { return f.now }

// A day is added up once its last hour can't be added up again, and readers then use it: with wrong numbers put in the daily totals, every long
// answer changes, so the equivalence tests really compare them.
func TestReadersUseDailyTotals(t *testing.T) {
	f := setup(t)
	catchUp(t, f.job(f.at))
	if want := f.now.Add(-15 * time.Minute).Truncate(time.Hour).Add(-time.Hour).Truncate(24 * time.Hour); !daysThrough(t, f.pool).Equal(want) {
		t.Fatalf("days_through = %s, want %s", daysThrough(t, f.pool), want)
	}
	daysMatchTheHours(t, f.pool)
	before := f.answers(t)
	exec(t, f.pool, `UPDATE check_rollup_days SET checks = checks + 1000`)
	after := f.answers(t)
	for k, v := range before {
		// Charts with points of less than a day need the hours: a day's total can't be split.
		hourly := len(k) > 6 && k[:6] == "series" && !(k[7:11] == "2880" || k[7:11] == "9600")
		if same := reflect.DeepEqual(v, after[k]); same != (hourly || k == "uptime 24h0m0s false" || k == "uptime 24h0m0s true "+f.monitors[0].String()[:4] ||
			k == "uptime 24h0m0s true "+f.monitors[2].String()[:4]) {
			t.Errorf("%s: unchanged by wrong daily totals is %v", k, same)
		}
	}
}

// Client pages count recent periods from a time in the middle of a day, so only the days before their 30-day period come from daily totals.
func TestClientPagesGiveTheSameAnswerWithDailyTotals(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	catchUp(t, f.job(f.at))
	var user, tag uuid.UUID
	if err := f.pool.QueryRow(ctx, `INSERT INTO users (email, password_hash) VALUES ('o@example.com', 'x') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `INSERT INTO tags (organization_id, name) VALUES ($1, 'client') RETURNING id`, f.org).Scan(&tag); err != nil {
		t.Fatal(err)
	}
	exec(t, f.pool, `INSERT INTO monitor_tags (monitor_id, tag_id) VALUES ($1, $3), ($2, $3)`, f.monitors[0], f.monitors[1], tag)
	plan := plans.NewService("http://localhost")
	_, token, err := clientlinks.NewService(f.pool, plan).Create(ctx, f.org, user, clientlinks.Input{Name: "Client", TagID: tag})
	if err != nil {
		t.Fatal(err)
	}
	page := func() []clientlinks.MonitorView {
		t.Helper()
		v, err := clientlinks.NewService(f.pool, plan).View(ctx, token) // a new service, so nothing is cached
		if err != nil {
			t.Fatal(err)
		}
		return v.Monitors
	}
	withDays := page()
	through := daysThrough(t, f.pool)
	exec(t, f.pool, `UPDATE rollup_state SET days_through = NULL`)
	if hourly := page(); !reflect.DeepEqual(hourly, withDays) {
		t.Errorf("the client page differs:\nhours: %+v\ndays:  %+v", hourly, withDays)
	}
	exec(t, f.pool, `UPDATE rollup_state SET days_through = $1`, through)
	exec(t, f.pool, `UPDATE check_rollup_days SET checks = checks + 1000`)
	wrong := page()
	for i := range wrong {
		if reflect.DeepEqual(wrong[i].Days, withDays[i].Days) || reflect.DeepEqual(wrong[i].Uptime["90d"], withDays[i].Uptime["90d"]) {
			t.Error("the daily bars and the 90-day uptime don't use daily totals")
		}
		if !reflect.DeepEqual(wrong[i].Uptime["30d"], withDays[i].Uptime["30d"]) {
			t.Error("the 30-day uptime reads whole days, which start at midnight and not 30 days ago")
		}
	}
}

// A day's total follows its hours: a late result, and a rebuild after results changed.
func TestDailyTotalsFollowTheirHours(t *testing.T) {
	f := setup(t)
	job := f.job(f.at)
	catchUp(t, job)
	day := f.now.Add(-5 * 24 * time.Hour).Truncate(24 * time.Hour)
	checks := func() int {
		t.Helper()
		u, err := reports.ComputeUptime(t.Context(), f.pool, f.org, &f.monitors[0], reports.Range{From: day, To: day.Add(24 * time.Hour), RetentionDays: 365})
		if err != nil {
			t.Fatal(err)
		}
		return u.TotalChecks
	}
	had := checks()
	exec(t, f.pool, `INSERT INTO check_results (monitor_id, checked_at, finished_at, success, error_category) VALUES ($1, $2, $2, false, 'missed_ping')`,
		f.monitors[0], day.Add(7*time.Hour+7*time.Minute))
	if _, err := job.Step(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := checks(); got != had+1 {
		t.Errorf("after a late result the day has %d checks, want %d", got, had+1)
	}
	daysMatchTheHours(t, f.pool)

	// Results restored from a backup, say: rebuilding the hours rebuilds the days.
	exec(t, f.pool, `DELETE FROM check_results WHERE monitor_id = $1 AND success AND checked_at >= $2 AND checked_at < $3`, f.monitors[1], day, day.Add(24*time.Hour))
	exec(t, f.pool, `UPDATE rollup_state SET through = NULL, seen_id = NULL`)
	catchUp(t, job)
	daysMatchTheHours(t, f.pool)
}

// The release before daily totals changes hours without their days: while it still runs during a deploy, or after going back to it. The next step
// of this one notices, and no reader uses the days until they are right again.
func TestDaysAreBuiltAgainAfterAnOlderRelease(t *testing.T) {
	f := setup(t)
	job := f.job(f.at)
	catchUp(t, job)
	// What the older release's step does for a late result: the hour and seen_id.
	exec(t, f.pool, `UPDATE check_rollups SET checks = checks + 1 WHERE monitor_id = $1 AND hour < $2`, f.monitors[0], f.now.Add(-10*24*time.Hour))
	exec(t, f.pool, `UPDATE rollup_state SET seen_id = seen_id + 1`)
	catchUp(t, job)
	daysMatchTheHours(t, f.pool)
}

// Days are added up as time passes, one at a time, and only whole ones.
func TestTheNextDayIsAddedOnceItHasSettled(t *testing.T) {
	f := setup(t)
	now := f.now.Truncate(24 * time.Hour).Add(75 * time.Minute) // 01:15: through is 01:00, and the day's last hour is added up once more
	job := f.job(func() time.Time { return now })
	catchUp(t, job)
	today := now.Truncate(24 * time.Hour)
	if got := daysThrough(t, f.pool); !got.Equal(today) {
		t.Fatalf("at 01:15 days_through = %s, want %s", got, today)
	}
	now = today.Add(24*time.Hour + 74*time.Minute)
	catchUp(t, job)
	if got := daysThrough(t, f.pool); !got.Equal(today) {
		t.Fatalf("at 01:14 the next day days_through = %s, want %s", got, today)
	}
	now = now.Add(time.Minute)
	catchUp(t, job)
	if got := daysThrough(t, f.pool); !got.Equal(today.Add(24 * time.Hour)) {
		t.Fatalf("at 01:15 the next day days_through = %s, want %s", got, today.Add(24*time.Hour))
	}
	daysMatchTheHours(t, f.pool)
}

// A full Enterprise account makes over two billion checks in two years, more than a 4-byte integer holds.
func TestUptimeOverBillionsOfChecks(t *testing.T) {
	f := setup(t)
	hour := f.now.Add(-100 * 24 * time.Hour).Truncate(time.Hour)
	for h := range 2 {
		exec(t, f.pool, `INSERT INTO check_rollups (monitor_id, hour, in_maintenance, checks, successes, ms_sum, ms_count, ms_max, phase_count)
			VALUES ($1, $2, false, 1500000000, 1500000000, 3000000000, 1500000000, 2, 1500000000)`, f.monitors[0], hour.Add(time.Duration(h)*time.Hour))
	}
	exec(t, f.pool, `UPDATE rollup_state SET through = $1`, hour.Add(2*time.Hour))
	u, err := reports.ComputeUptime(t.Context(), f.pool, f.org, nil, reports.Range{From: hour, To: hour.Add(2 * time.Hour), RetentionDays: 365})
	if err != nil {
		t.Fatal(err)
	}
	if u.TotalChecks != 3_000_000_000 || u.AvgResponseMs == nil || *u.AvgResponseMs != 2 || u.AvgTimings == nil || u.AvgTimings.Checks != 3_000_000_000 {
		t.Errorf("uptime over 3 billion checks: %+v", u)
	}
}
