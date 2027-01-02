package packed_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/database"
	"hawkeye/internal/metrics"
	"hawkeye/internal/packed"
	"hawkeye/internal/testutil"
	"hawkeye/migrations"
)

var (
	quiet = slog.New(slog.NewTextHandler(io.Discard, nil))
	// now is mid-morning: the day that ended three days ago is due, the one after it isn't.
	now = time.Date(2026, 12, 20, 10, 20, 0, 0, time.UTC)
	all = []packed.Column{packed.ID, packed.Success, packed.HTTPStatusCode, packed.ResponseTimeMs, packed.ErrorCategory, packed.ErrorSummary,
		packed.InMaintenance, packed.Recheck, packed.Steps, packed.TraceID, packed.DNSMs, packed.ConnectMs, packed.TLSMs, packed.WaitMs, packed.Redirects}
)

func list(cols []packed.Column) string {
	s := []string{"monitor_id", "region", "checked_at"}
	for _, c := range cols {
		s = append(s, string(c))
	}
	return strings.Join(s, ", ")
}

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

// seed makes two monitors with ten days of results of every kind up to now: times with microseconds, two regions, failures with and without a
// summary, maintenance, re-checks, steps, trace IDs, and values missing from some results or from all of a day's.
func seed(t *testing.T, pool *pgxpool.Pool) (a, b uuid.UUID) {
	t.Helper()
	var org uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&org); err != nil {
		t.Fatal(err)
	}
	for _, id := range []*uuid.UUID{&a, &b} {
		if err := pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds) VALUES ($1, 'm', 'https://example.com', 300)
			RETURNING id`, org).Scan(id); err != nil {
			t.Fatal(err)
		}
	}
	exec(t, pool, `INSERT INTO check_results (monitor_id, checked_at, finished_at, success, http_status_code, response_time_ms, error_category, error_summary,
			in_maintenance, region, steps, trace_id, recheck, dns_ms, connect_ms, tls_ms, wait_ms, redirects)
		SELECT $1, t, t, ok, CASE WHEN ok THEN 200 WHEN g % 2 = 0 THEN 503 END, CASE WHEN g % 11 <> 0 THEN 40000 + g END,
			CASE WHEN NOT ok THEN 'http_status' END, CASE WHEN NOT ok AND g % 3 = 0 THEN 'HTTP 503, "quoted", {braces} and NULL' END,
			g % 50 = 0, CASE WHEN g % 2 = 0 THEN 'primary' ELSE 'pl:x' END,
			CASE WHEN g % 5 = 0 THEN jsonb_build_array(jsonb_build_object('name', 'Sign in', 'ms', g)) END, CASE WHEN g % 4 = 0 THEN md5(g::text) END, g % 23 = 0,
			CASE WHEN g % 6 <> 0 THEN g % 30 END, CASE WHEN g % 6 <> 0 THEN g % 40 END, CASE WHEN g % 6 <> 0 THEN g % 50 END, CASE WHEN g % 6 <> 0 THEN g % 60 END,
			CASE WHEN g % 6 <> 0 THEN g % 2 END
		FROM (SELECT g, $2::timestamptz - g * interval '5 minutes 0.123457 seconds' AS t, g % 7 <> 0 AS ok FROM generate_series(1, 2880) g) s`, a, now)
	exec(t, pool, `INSERT INTO check_results (monitor_id, checked_at, finished_at, success) SELECT $1, $2::timestamptz - g * interval '1 day', $2, true
		FROM generate_series(1, 10) g`, b, now)
	return a, b
}

// rolledUp says the hourly totals cover everything up to through.
func rolledUp(t *testing.T, pool *pgxpool.Pool, through time.Time) {
	t.Helper()
	exec(t, pool, `UPDATE rollup_state SET through = $1, seen_id = (SELECT max(id) FROM check_results)`, through)
}

func job(pool *pgxpool.Pool) *packed.Job {
	return packed.NewJob(pool, packed.Config{Pause: time.Nanosecond, Now: func() time.Time { return now }}, metrics.New(), quiet)
}

func run(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	n, err := job(pool).RunOnce(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// read is the results of both tables checked in [lo, hi), as text so that types show too.
func read(t *testing.T, pool *pgxpool.Pool, lo, hi time.Time, cols ...packed.Column) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT u::text FROM (SELECT `+list(cols)+` FROM check_results WHERE checked_at >= $1 AND checked_at < $2 UNION ALL `+
		packed.Rows("check_results_packed p", "true", "$1", "$2", cols...)+`) u ORDER BY monitor_id, checked_at, region`, lo, hi)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func same(t *testing.T, what string, want, got []string) {
	t.Helper()
	if len(want) == 0 || reflect.DeepEqual(want, got) {
		if len(want) == 0 {
			t.Errorf("%s: nothing to compare", what)
		}
		return
	}
	for i := range min(len(want), len(got)) {
		if want[i] != got[i] {
			t.Fatalf("%s: result %d of %d (now %d)\nbefore %s\nafter  %s", what, i, len(want), len(got), want[i], got[i])
		}
	}
	t.Fatalf("%s: %d results, now %d", what, len(want), len(got))
}

func TestPackingKeepsEveryResultExactly(t *testing.T) {
	pool := testutil.NewPool(t)
	a, _ := seed(t, pool)
	rolledUp(t, pool, now.Truncate(time.Hour))
	day := 24 * time.Hour
	due := now.Add(-3 * day).Truncate(day) // results before it are packed
	type span struct {
		name   string
		lo, hi time.Time
	}
	spans := []span{
		{"everything", now.Add(-20 * day), now},
		{"mid-hour to mid-hour", now.Add(-6*day + 7*time.Minute), now.Add(-4*day + 41*time.Minute)},
		{"a few minutes", due.Add(-10*time.Hour + 3*time.Minute), due.Add(-10*time.Hour + 48*time.Minute)},
		{"across midnight", due.Add(-day - 20*time.Minute), due.Add(-day + 20*time.Minute)},
		{"one whole hour", due.Add(-time.Hour), due},
		{"packed and not", due.Add(-time.Hour), due.Add(time.Hour)},
	}
	var exact time.Time // a range that starts exactly at a result includes it, and one that ends there doesn't
	if err := pool.QueryRow(t.Context(), `SELECT checked_at FROM check_results WHERE monitor_id = $1 AND checked_at < $2 ORDER BY checked_at DESC LIMIT 1 OFFSET 100`,
		a, due).Scan(&exact); err != nil {
		t.Fatal(err)
	}
	spans = append(spans, span{"from a result", exact, exact.Add(time.Hour)}, span{"up to a result", exact.Add(-time.Hour), exact})
	before := map[string][]string{}
	for _, s := range spans {
		before[s.name] = read(t, pool, s.lo, s.hi, all...)
	}
	few := read(t, pool, spans[1].lo, spans[1].hi, packed.Recheck, packed.WaitMs, packed.Success)
	want := count(t, pool, `SELECT count(*) FROM check_results WHERE checked_at < $1`, due)

	if n := run(t, pool); n != want || n == 0 {
		t.Fatalf("%d results packed, want %d", n, want)
	}
	if left := count(t, pool, `SELECT count(*) FROM check_results WHERE checked_at < $1`, due); left != 0 {
		t.Fatalf("%d results due are still rows", left)
	}
	if kept := count(t, pool, `SELECT count(*) FROM check_results`); kept == 0 {
		t.Fatal("recent results must stay as rows")
	}
	for _, s := range spans {
		same(t, s.name, before[s.name], read(t, pool, s.lo, s.hi, all...))
	}
	same(t, "a few columns", few, read(t, pool, spans[1].lo, spans[1].hi, packed.Recheck, packed.WaitMs, packed.Success))
	if n := run(t, pool); n != 0 {
		t.Fatalf("a second pass moved %d results", n)
	}
}

// A result recorded days late (a heartbeat's missed deadline once the worker is back) joins its packed day, but not before the rollup job has seen it.
func TestALateResultJoinsItsPackedDay(t *testing.T) {
	pool := testutil.NewPool(t)
	a, _ := seed(t, pool)
	rolledUp(t, pool, now.Truncate(time.Hour))
	run(t, pool)
	from := now.Add(-20 * 24 * time.Hour)
	days := count(t, pool, `SELECT count(*) FROM check_results_packed`)
	exec(t, pool, `INSERT INTO check_results (monitor_id, checked_at, finished_at, success, error_category) VALUES ($1, $2, now(), false, 'missed_ping')`,
		a, now.Add(-6*24*time.Hour+time.Second))
	before := read(t, pool, from, now, all...)
	if n := run(t, pool); n != 0 {
		t.Fatalf("%d results were packed before the rollup job saw them", n)
	}
	rolledUp(t, pool, now.Truncate(time.Hour))
	if n := run(t, pool); n != 1 {
		t.Fatalf("%d results packed, want the late one", n)
	}
	same(t, "with the late result", before, read(t, pool, from, now, all...))
	if got := count(t, pool, `SELECT count(*) FROM check_results_packed`); got != days {
		t.Fatalf("%d packed days, want the same %d", got, days)
	}
}

func TestOnlyDaysTheHourlyTotalsCoverArePacked(t *testing.T) {
	pool := testutil.NewPool(t)
	seed(t, pool)
	if n := run(t, pool); n != 0 {
		t.Fatalf("%d results packed before any totals exist", n)
	}
	day := now.Truncate(24 * time.Hour).Add(-5 * 24 * time.Hour)
	rolledUp(t, pool, day) // the rollup job adds up the hour before this again on its next step, from the results
	run(t, pool)
	if n := count(t, pool, `SELECT count(*) FROM check_results_packed WHERE day >= $1::date - 1`, day.Format(time.DateOnly)); n != 0 {
		t.Fatalf("%d days the rollup job still needs were packed", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM check_results_packed WHERE day = $1::date - 2`, day.Format(time.DateOnly)); n == 0 {
		t.Fatal("the day before should be packed")
	}
}

func TestOnlyOneProcessPacks(t *testing.T) {
	pool := testutil.NewPool(t)
	seed(t, pool)
	rolledUp(t, pool, now.Truncate(time.Hour))
	conn, err := pool.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(t.Context(), `SELECT pg_advisory_lock(1213681740)`); err != nil {
		t.Fatal(err)
	}
	if n := run(t, pool); n != 0 {
		t.Fatalf("%d results packed while another process holds the lock", n)
	}
	if _, err := conn.Exec(t.Context(), `SELECT pg_advisory_unlock(1213681740)`); err != nil {
		t.Fatal(err)
	}
	if n := run(t, pool); n == 0 {
		t.Fatal("nothing packed once the lock is free")
	}
}

// One monitor's failure leaves its results where they are and doesn't stop the others.
func TestAFailedMonitorKeepsItsResultsAndTheOthersArePacked(t *testing.T) {
	pool := testutil.NewPool(t)
	a, b := seed(t, pool)
	rolledUp(t, pool, now.Truncate(time.Hour))
	exec(t, pool, fmt.Sprintf(`ALTER TABLE check_results_packed ADD CONSTRAINT broken CHECK (monitor_id <> '%s')`, a))
	rows := count(t, pool, `SELECT count(*) FROM check_results WHERE monitor_id = $1`, a)
	if _, err := job(pool).RunOnce(t.Context()); err == nil || !strings.Contains(err.Error(), a.String()) {
		t.Fatalf("the failure must be reported with its monitor: %v", err)
	}
	if got := count(t, pool, `SELECT count(*) FROM check_results WHERE monitor_id = $1`, a); got != rows {
		t.Fatalf("the failed monitor has %d results, had %d", got, rows)
	}
	if count(t, pool, `SELECT count(*) FROM check_results_packed WHERE monitor_id = $1`, b) == 0 {
		t.Fatal("the other monitor was not packed")
	}
}

func TestLastTimesReachesPackedDays(t *testing.T) {
	pool := testutil.NewPool(t)
	a, b := seed(t, pool)
	times := func(monitor uuid.UUID, n int, and string, cols ...packed.Column) []time.Time {
		t.Helper()
		rows, err := pool.Query(t.Context(), packed.LastTimes("$1", "$2", and, cols...), monitor, n)
		if err != nil {
			t.Fatal(err)
		}
		out, err := pgx.CollectRows(rows, pgx.RowTo[time.Time])
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	ok := func(monitor uuid.UUID, n int) []time.Time {
		return times(monitor, n, "AND success AND NOT recheck", packed.Success, packed.Recheck)
	}
	type key struct {
		m  uuid.UUID
		n  int
		ok bool
	}
	before := map[key][]time.Time{}
	for _, m := range []uuid.UUID{a, b} {
		for _, n := range []int{1, 3, 6} {
			before[key{m, n, false}], before[key{m, n, true}] = times(m, n, ""), ok(m, n)
		}
	}
	rolledUp(t, pool, now.Truncate(time.Hour))
	run(t, pool)
	check := func() {
		t.Helper()
		for k, want := range before {
			got := times(k.m, k.n, "")
			if k.ok {
				got = ok(k.m, k.n)
			}
			if len(want) != k.n || !reflect.DeepEqual(got, want) {
				t.Errorf("last %d of %s (successful only: %v)\nbefore %v\nafter  %v", k.n, k.m, k.ok, want, got)
			}
		}
	}
	check()
	// A busy monitor paused for a week has only packed results.
	before = map[key][]time.Time{}
	exec(t, pool, `DELETE FROM check_results`)
	if got := times(a, 3, ""); len(got) != 3 || !got[0].After(got[2]) {
		t.Fatalf("a paused monitor's last results: %v", got)
	}
}

func TestHasHour(t *testing.T) {
	pool := testutil.NewPool(t)
	_, b := seed(t, pool) // one result a day, at 10:20
	rolledUp(t, pool, now.Truncate(time.Hour))
	run(t, pool)
	day := now.Truncate(24 * time.Hour).Add(-6 * 24 * time.Hour)
	for h := range 24 {
		var has bool
		if err := pool.QueryRow(t.Context(), `SELECT `+packed.HasHour("$1", "$2::timestamptz"), b, day.Add(time.Duration(h)*time.Hour)).Scan(&has); err != nil {
			t.Fatal(err)
		}
		if has != (h == 10) {
			t.Errorf("hour %d: %v", h, has)
		}
	}
}

// Going back a version puts packed results back as rows, so no history is lost.
func TestMigratingDownUnpacks(t *testing.T) {
	url := testutil.NewDatabase(t)
	connect := func() *pgxpool.Pool {
		t.Helper()
		pool, err := database.Connect(context.Background(), url, 4, 10*time.Second, database.DefaultLimits)
		if err != nil {
			t.Fatal(err)
		}
		return pool
	}
	rows := func(pool *pgxpool.Pool) []string {
		t.Helper()
		r, err := pool.Query(t.Context(), `SELECT u::text FROM (SELECT `+list(all)+` FROM check_results) u ORDER BY monitor_id, checked_at, region`)
		if err != nil {
			t.Fatal(err)
		}
		out, err := pgx.CollectRows(r, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	pool := connect()
	seed(t, pool)
	rolledUp(t, pool, now.Truncate(time.Hour))
	before := rows(pool)
	run(t, pool)
	pool.Close()
	for {
		v, _, err := database.Version(url, migrations.FS)
		if err != nil {
			t.Fatal(err)
		}
		if v < 91 {
			break
		}
		if err := database.MigrateDown(url, migrations.FS); err != nil {
			t.Fatal(err)
		}
	}
	pool = connect()
	defer pool.Close()
	same(t, "after going down", before, rows(pool))
	exec(t, pool, `INSERT INTO check_results (monitor_id, checked_at, finished_at, success) SELECT id, now(), now(), true FROM monitors LIMIT 1`)
}
