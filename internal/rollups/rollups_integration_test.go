package rollups_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/metrics"
	"hawkeye/internal/packed"
	"hawkeye/internal/plans"
	"hawkeye/internal/reports"
	"hawkeye/internal/retention"
	"hawkeye/internal/rollups"
	"hawkeye/internal/statuspage"
	"hawkeye/internal/testutil"
	"hawkeye/internal/weeklysummary"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

type fixture struct {
	pool     *pgxpool.Pool
	org      uuid.UUID
	monitors []uuid.UUID // the last one is deleted
	now      time.Time
}

func newOrg(t *testing.T, pool *pgxpool.Pool, plan string) uuid.UUID {
	t.Helper()
	var org uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&org); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO subscriptions (organization_id, plan_id, status) SELECT $1, id, 'active' FROM plans WHERE code = $2`, org, plan); err != nil {
		t.Fatal(err)
	}
	return org
}

// results adds roughly one result every interval (with random gaps) for days back from now: about 10% failed, some without a response time,
// about 5% during maintenance, from two regions.
func results(t *testing.T, pool *pgxpool.Pool, monitor uuid.UUID, days, interval int) {
	t.Helper()
	// About 70% have a timing breakdown (older results and other monitor types have none).
	if _, err := pool.Exec(t.Context(), `INSERT INTO check_results (monitor_id, checked_at, finished_at, success, http_status_code, response_time_ms,
			error_category, in_maintenance, region, dns_ms, connect_ms, tls_ms, wait_ms, redirects)
		SELECT $1, t, t, ok, CASE WHEN ok THEN 200 ELSE 503 END, CASE WHEN random() < 0.1 THEN NULL ELSE (random() * 900)::int END,
			CASE WHEN ok THEN NULL ELSE 'http_status' END, random() < 0.05, CASE WHEN random() < 0.5 THEN 'primary' ELSE 'eu' END,
			CASE WHEN timed THEN (random() * 40)::int END, CASE WHEN timed THEN (random() * 60)::int END, CASE WHEN timed THEN (random() * 90)::int END,
			CASE WHEN timed THEN (random() * 700)::int END, CASE WHEN timed THEN (random() * 1.3)::int END
		FROM (SELECT now() - make_interval(days => $2) + make_interval(secs => g * $3 + floor(random() * $3 / 2)) AS t, random() > 0.1 AS ok,
				random() < 0.7 AS timed
			FROM generate_series(0, $2 * 86400 / $3) g) s
		WHERE t < now()`, monitor, days, interval); err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T) fixture {
	t.Helper()
	pool := testutil.NewPoolSize(t, 10)
	ctx := t.Context()
	f := fixture{pool: pool, org: newOrg(t, pool, "agency"), now: time.Now().UTC()}
	for i := range 3 {
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO monitors (organization_id, name, url, check_interval_seconds) VALUES ($1, $2, 'https://example.com', 60)
			RETURNING id`, f.org, fmt.Sprintf("site %d", i)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		f.monitors = append(f.monitors, id)
		results(t, pool, id, 40, 120+i*37)
	}
	if _, err := pool.Exec(ctx, `UPDATE monitors SET deleted_at = now() WHERE id = $1`, f.monitors[2]); err != nil {
		t.Fatal(err)
	}
	// Another organization's results must never be counted.
	other := newOrg(t, pool, "agency")
	var id uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO monitors (organization_id, name, url, check_interval_seconds) VALUES ($1, 'x', 'https://example.net', 60)
		RETURNING id`, other).Scan(&id); err != nil {
		t.Fatal(err)
	}
	results(t, pool, id, 40, 60)

	var page uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO status_pages (organization_id, slug, title, published) VALUES ($1, 'rollup-test', 'Status', true) RETURNING id`,
		f.org).Scan(&page); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO status_page_monitors (page_id, monitor_id, position) VALUES ($1, $2, 1), ($1, $3, 2)`,
		page, f.monitors[0], f.monitors[1]); err != nil {
		t.Fatal(err)
	}
	return f
}

// answers is everything that adds up results, as the app would show it at f.now.
func (f fixture) answers(t *testing.T) map[string]any {
	t.Helper()
	ctx := t.Context()
	out := map[string]any{}
	odd := f.now.Add(-17 * time.Minute) // ranges that end and start mid-hour
	for _, span := range []time.Duration{24 * time.Hour, 7 * 24 * time.Hour, 30 * 24 * time.Hour, 39*24*time.Hour + 41*time.Minute,
		120 * 24 * time.Hour, 400 * 24 * time.Hour} { // the last two draw charts with points of a day and of three days
		r := reports.Range{From: odd.Add(-span), To: odd, RetentionDays: 365}
		for _, who := range []*uuid.UUID{nil, &f.monitors[0], &f.monitors[2]} {
			label := fmt.Sprintf("%v %v", span, who != nil)
			if who != nil {
				label += " " + who.String()[:4]
			}
			u, err := reports.ComputeUptime(ctx, f.pool, f.org, who, r)
			if err != nil {
				t.Fatal(err)
			}
			out["uptime "+label] = u
			pts, bucket, err := reports.Series(ctx, f.pool, f.org, who, r)
			if err != nil {
				t.Fatal(err)
			}
			out[fmt.Sprintf("series %s (bucket %d)", label, bucket)] = pts
		}
	}
	page, err := statuspage.NewService(f.pool, plans.NewService("http://localhost")).Public(ctx, "rollup-test")
	if err != nil {
		t.Fatal(err)
	}
	out["status page"] = page.Monitors
	m, err := reports.BuildMonthly(ctx, f.pool, f.org, f.monitors[0], f.now.AddDate(0, -1, 0), f.now, 365)
	if err != nil {
		t.Fatal(err)
	}
	out["monthly"] = []any{m.Uptime, m.Days}
	w, err := weeklysummary.Build(ctx, f.pool, f.org, "o", odd.Add(-7*24*time.Hour), odd, f.now)
	if err != nil {
		t.Fatal(err)
	}
	out["weekly"] = w
	return out
}

func catchUp(t *testing.T, job *rollups.Job) {
	t.Helper()
	for range 1000 {
		more, err := job.Step(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !more {
			return
		}
	}
	t.Fatal("the job never caught up")
}

func compare(t *testing.T, want, got map[string]any) {
	t.Helper()
	for k, w := range want {
		if !reflect.DeepEqual(w, got[k]) {
			t.Errorf("%s differs with rollups:\nraw:     %+v\nrollups: %+v", k, w, got[k])
		}
	}
}

func rollupCount(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM check_rollups`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestEveryReaderGivesTheSameAnswerWithRollups(t *testing.T) {
	f := setup(t)
	raw := f.answers(t) // rollup_state.through is NULL: raw results only

	job := rollups.NewJob(f.pool, rollups.JobConfig{Now: func() time.Time { return f.now }}, metrics.New(), quiet)
	catchUp(t, job)
	through, err := rollups.Through(t.Context(), f.pool)
	if err != nil {
		t.Fatal(err)
	}
	if want := f.now.Add(-15 * time.Minute).Truncate(time.Hour); !through.Equal(want) {
		t.Fatalf("through = %s, want %s", through, want)
	}
	if rollupCount(t, f.pool) < 1000 {
		t.Fatalf("only %d rollup rows", rollupCount(t, f.pool))
	}
	compare(t, raw, f.answers(t))
	if t.Failed() {
		return
	}

	// A result recorded late for an hour already added up (as the heartbeat sweeper does for a missed deadline once the worker is back) is
	// added on the next step.
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO check_results (monitor_id, checked_at, finished_at, success, error_category)
		VALUES ($1, $2, $2, false, 'missed_ping')`, f.monitors[0], f.now.Add(-50*time.Hour).Truncate(time.Hour).Add(7*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(t.Context(), `UPDATE rollup_state SET through = NULL, seen_id = (SELECT seen_id FROM rollup_state)`); err != nil {
		t.Fatal(err)
	}
	raw = f.answers(t)
	if _, err := f.pool.Exec(t.Context(), `UPDATE rollup_state SET through = $1`, through); err != nil {
		t.Fatal(err)
	}
	if _, err := job.Step(t.Context()); err != nil {
		t.Fatal(err)
	}
	compare(t, raw, f.answers(t))
}

// pages is the check history list, read a page at a time over whole and partial days, and what it says the total is.
func (f fixture) pages(t *testing.T) map[string]any {
	t.Helper()
	out := map[string]any{}
	for _, span := range []time.Duration{3 * time.Hour, 5*24*time.Hour + 13*time.Minute, 39*24*time.Hour + 41*time.Minute} {
		r := reports.Range{From: f.now.Add(-17*time.Minute - span), To: f.now.Add(-17 * time.Minute), RetentionDays: 365}
		_, total, err := reports.Results(t.Context(), f.pool, f.org, f.monitors[0], r, 1, 0)
		if err != nil || total == 0 {
			t.Fatalf("total %d, %v", total, err)
		}
		for i, page := range [][2]int{{50, 0}, {100, total / 20}, {200, total / 10}, {100, total / 2}, {200, total - 90}, {50, total + 10}} {
			list, n, err := reports.Results(t.Context(), f.pool, f.org, f.monitors[0], r, page[0], max(0, page[1]))
			if err != nil {
				t.Fatal(err)
			}
			out[fmt.Sprintf("%v, page %d", span, i)] = []any{n, list}
		}
	}
	return out
}

// Packing old results (internal/packed) changes no answer: not uptime, charts, status pages, reports or the history list, for any range and with a
// stats reset in the middle of a packed hour. Totals can still be rebuilt from packed days, and a result recorded late for one still counts.
func TestEveryReaderGivesTheSameAnswerOncePacked(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	job := rollups.NewJob(f.pool, rollups.JobConfig{Now: func() time.Time { return f.now }}, metrics.New(), quiet)
	catchUp(t, job)
	everything := func() map[string]any {
		out := f.answers(t)
		for k, v := range f.pages(t) {
			out["history "+k] = v
		}
		return out
	}
	reset := func(at any) {
		t.Helper()
		if _, err := f.pool.Exec(ctx, `UPDATE monitors SET stats_since = $2 WHERE id = $1`, f.monitors[0], at); err != nil {
			t.Fatal(err)
		}
	}
	mid := f.now.Add(-10 * 24 * time.Hour).Truncate(time.Hour).Add(23*time.Minute + 17*time.Microsecond)
	before := everything()
	reset(mid)
	beforeReset := everything()
	reset(nil)
	hists, _ := gotHists(t, f.pool)

	pack := func() int {
		t.Helper()
		n, err := packed.NewJob(f.pool, packed.Config{Pause: time.Nanosecond, Now: func() time.Time { return f.now }}, metrics.New(), quiet).RunOnce(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := pack(); n < 10000 {
		t.Fatalf("only %d results packed", n)
	}
	compare(t, before, everything())
	reset(mid)
	compare(t, beforeReset, everything())
	reset(nil)
	if t.Failed() {
		return
	}

	// Without totals, every reader adds up the packed results themselves, and the job can build the totals again from them.
	if _, err := f.pool.Exec(ctx, `UPDATE rollup_state SET through = NULL, seen_id = NULL`); err != nil {
		t.Fatal(err)
	}
	compare(t, before, everything())
	if _, err := f.pool.Exec(ctx, `DELETE FROM check_rollups`); err != nil {
		t.Fatal(err)
	}
	catchUp(t, job)
	compare(t, before, everything())
	if got, _ := gotHists(t, f.pool); !reflect.DeepEqual(got, hists) {
		t.Errorf("rebuilt histograms differ: %d hours, had %d", len(got), len(hists))
	}
	if t.Failed() {
		return
	}

	// A late result for a packed day is added to its hour's totals without losing the rest, before and after it is packed too.
	late := f.now.Add(-6 * 24 * time.Hour).Truncate(time.Hour).Add(7 * time.Minute)
	r := reports.Range{From: late.Truncate(time.Hour), To: late.Truncate(time.Hour).Add(time.Hour), RetentionDays: 365}
	hour := func() int {
		t.Helper()
		u, err := reports.ComputeUptime(ctx, f.pool, f.org, &f.monitors[0], r)
		if err != nil {
			t.Fatal(err)
		}
		return u.TotalChecks
	}
	had := hour()
	if _, err := f.pool.Exec(ctx, `INSERT INTO check_results (monitor_id, checked_at, finished_at, success, error_category) VALUES ($1, $2, $2, false, 'missed_ping')`,
		f.monitors[0], late); err != nil {
		t.Fatal(err)
	}
	if _, err := job.Step(ctx); err != nil {
		t.Fatal(err)
	}
	if got := hour(); got != had+1 || had == 0 {
		t.Fatalf("the late result's hour has %d checks, want %d", got, had+1)
	}
	if n := pack(); n != 1 {
		t.Fatalf("%d packed, want the late one", n)
	}
	if got := hour(); got != had+1 {
		t.Fatalf("once packed, %d checks, want %d", got, had+1)
	}
}

// Immediate re-checks decide a monitor's health but count in no uptime or response time, raw or added up: every reader's answer is the same
// with them as without.
func TestRechecksAreLeftOutOfEveryReader(t *testing.T) {
	f := setup(t)
	without := f.answers(t)
	for _, id := range f.monitors {
		if _, err := f.pool.Exec(t.Context(), `INSERT INTO check_results (monitor_id, checked_at, finished_at, success, http_status_code, response_time_ms, error_category, region, recheck)
			SELECT monitor_id, checked_at + interval '15 seconds', finished_at + interval '15 seconds', g % 2 = 0, CASE WHEN g % 2 = 0 THEN 200 ELSE 503 END,
				29000, CASE WHEN g % 2 = 0 THEN NULL ELSE 'http_status' END, region, true
			FROM (SELECT *, row_number() OVER () AS g FROM check_results WHERE monitor_id = $1 AND NOT success) s`, id); err != nil {
			t.Fatal(err)
		}
	}
	compare(t, without, f.answers(t))
	job := rollups.NewJob(f.pool, rollups.JobConfig{Now: func() time.Time { return f.now }}, metrics.New(), quiet)
	catchUp(t, job)
	compare(t, without, f.answers(t))
}

// A stats reset makes every reader count a monitor from the reset, as if its history began there: the same with rollups as without, wherever the
// reset falls in an hour, and only for that monitor.
func TestEveryReaderCountsFromAStatsReset(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	job := rollups.NewJob(f.pool, rollups.JobConfig{Now: func() time.Time { return f.now }}, metrics.New(), quiet)
	catchUp(t, job)
	through, err := rollups.Through(ctx, f.pool)
	if err != nil {
		t.Fatal(err)
	}
	odd := f.now.Add(-17 * time.Minute)
	setReset := func(at *time.Time) {
		t.Helper()
		if _, err := f.pool.Exec(ctx, `UPDATE monitors SET stats_since = $2 WHERE id = $1`, f.monitors[0], at); err != nil {
			t.Fatal(err)
		}
	}
	uptime := func(who *uuid.UUID, from time.Time) reports.Uptime {
		t.Helper()
		u, err := reports.ComputeUptime(ctx, f.pool, f.org, who, reports.Range{From: from, To: odd, RetentionDays: 365})
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	month := odd.Add(-30 * 24 * time.Hour)
	ten := f.now.Add(-10 * 24 * time.Hour).Truncate(time.Hour)
	for _, c := range []struct {
		name string
		at   time.Time
	}{{"mid-hour", ten.Add(23 * time.Minute)}, {"on the hour", ten}, {"at midnight", ten.Truncate(24 * time.Hour)},
		{"just after midnight", ten.Truncate(24 * time.Hour).Add(7 * time.Minute)}, {"late in the day", ten.Truncate(24 * time.Hour).Add(23*time.Hour + 41*time.Minute)}, {"in the last rolled-up hour", through.Add(-time.Hour).Add(41 * time.Minute)},
		{"after the rollups", through.Add(odd.Sub(through) / 2)}} {
		t.Run(c.name, func(t *testing.T) {
			if !c.at.Before(odd.Add(-4 * time.Minute)) {
				t.Skip("no raw results between the rollups and the end of the range at this minute of the hour")
			}
			setReset(nil)
			want0, want1 := uptime(&f.monitors[0], c.at), uptime(&f.monitors[1], month)
			setReset(&c.at)
			got0, got1, all := uptime(&f.monitors[0], month), uptime(&f.monitors[1], month), uptime(nil, month)
			if got0.TotalChecks != want0.TotalChecks || got0.SuccessfulChecks != want0.SuccessfulChecks || want0.TotalChecks == 0 {
				t.Errorf("the reset monitor counts from the reset: got %d/%d, want %d/%d", got0.SuccessfulChecks, got0.TotalChecks,
					want0.SuccessfulChecks, want0.TotalChecks)
			}
			if got1.TotalChecks != want1.TotalChecks {
				t.Errorf("another monitor is untouched: got %d, want %d", got1.TotalChecks, want1.TotalChecks)
			}
			if all.TotalChecks != got0.TotalChecks+got1.TotalChecks {
				t.Errorf("the organization adds each monitor from its own start: %d != %d + %d", all.TotalChecks, got0.TotalChecks, got1.TotalChecks)
			}
			withRollups := f.answers(t)
			if _, err := f.pool.Exec(ctx, `UPDATE rollup_state SET through = NULL`); err != nil {
				t.Fatal(err)
			}
			raw := f.answers(t)
			if _, err := f.pool.Exec(ctx, `UPDATE rollup_state SET through = $1`, through); err != nil {
				t.Fatal(err)
			}
			compare(t, raw, withRollups)
		})
	}
}

func TestStepsAreRepeatableAndOnlyAddClosedHours(t *testing.T) {
	f := setup(t)
	now := f.now
	job := rollups.NewJob(f.pool, rollups.JobConfig{Now: func() time.Time { return now }, Chunk: 24 * time.Hour}, metrics.New(), quiet)
	catchUp(t, job)
	before := rollupCount(t, f.pool)
	var newest time.Time
	if err := f.pool.QueryRow(t.Context(), `SELECT max(hour) FROM check_rollups`).Scan(&newest); err != nil {
		t.Fatal(err)
	}
	if !newest.Before(now.Add(-15 * time.Minute).Truncate(time.Hour)) {
		t.Fatalf("an hour that hasn't settled was added up: %s", newest)
	}
	// Doing it again, from scratch, gives the same rows.
	if _, err := f.pool.Exec(t.Context(), `UPDATE rollup_state SET through = NULL, seen_id = NULL`); err != nil {
		t.Fatal(err)
	}
	catchUp(t, job)
	if after := rollupCount(t, f.pool); after != before {
		t.Fatalf("%d rows after rebuilding, %d before", after, before)
	}
	// An hour later, one more hour is added.
	now = now.Add(time.Hour)
	if _, err := job.Step(t.Context()); err != nil {
		t.Fatal(err)
	}
	through, _ := rollups.Through(t.Context(), f.pool)
	if want := now.Add(-15 * time.Minute).Truncate(time.Hour); !through.Equal(want) {
		t.Fatalf("through = %s, want %s", through, want)
	}
}

func TestTheFirstRunWithNoResultsStartsNow(t *testing.T) {
	pool := testutil.NewPool(t)
	now := time.Date(2026, 11, 16, 10, 20, 0, 0, time.UTC)
	job := rollups.NewJob(pool, rollups.JobConfig{Now: func() time.Time { return now }}, metrics.New(), quiet)
	if more, err := job.Step(t.Context()); err != nil || more {
		t.Fatalf("more %v, err %v", more, err)
	}
	through, _ := rollups.Through(t.Context(), pool)
	if want := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC); !through.Equal(want) {
		t.Fatalf("through = %s, want %s", through, want)
	}
}

func TestRetentionDeletesTotalsWithTheResults(t *testing.T) {
	pool := testutil.NewPool(t)
	ctx := context.Background()
	org := newOrg(t, pool, "free") // keeps 7 days
	var id uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO monitors (organization_id, name, url, check_interval_seconds) VALUES ($1, 'x', 'https://example.com', 300)
		RETURNING id`, org).Scan(&id); err != nil {
		t.Fatal(err)
	}
	const interval = 600
	results(t, pool, id, 10, interval)
	catchUp(t, rollups.NewJob(pool, rollups.JobConfig{}, metrics.New(), quiet))
	if _, err := retention.New(pool, retention.Config{}, metrics.New(), quiet).RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var oldResult, oldTotal *time.Time
	if err := pool.QueryRow(ctx, `SELECT (SELECT min(checked_at) FROM check_results), (SELECT min(hour) FROM check_rollups)`).Scan(&oldResult, &oldTotal); err != nil {
		t.Fatal(err)
	}
	if oldResult == nil || oldTotal == nil {
		t.Fatal("everything was deleted")
	}
	// An hour's totals stay until the whole hour is past the cutoff, while its results go one by one. So when the cutoff falls late in an hour,
	// that hour's last results can already be gone while its totals rightly stay: the oldest result left can be up to one gap between results
	// (the interval plus up to half of it, see results) after the end of the oldest hour of totals, and no more.
	if gap := interval * 3 / 2 * time.Second; oldTotal.Add(time.Hour + gap).Before(*oldResult) {
		t.Fatalf("totals from %s outlived the results (oldest %s)", oldTotal, oldResult)
	}
	if time.Since(*oldTotal) > 8*24*time.Hour {
		t.Fatalf("totals from %s were kept past the 7-day history", oldTotal)
	}
}

// A monitor checked every 30 seconds keeps 30 days of individual results and its totals for the plan's whole history: uptime over 40 days is
// unchanged after retention, a rebuild keeps the totals whose results are gone, and nothing is deleted while totals aren't built.
func TestSubMinuteMonitorsKeepTotalsLongerThanResults(t *testing.T) {
	pool := testutil.NewPoolSize(t, 10)
	ctx := context.Background()
	// The interval change isn't released yet: allow 30-second checks in this test database only.
	if _, err := pool.Exec(ctx, `ALTER TABLE monitors DROP CONSTRAINT monitors_check_interval_seconds_check`); err != nil {
		t.Fatal(err)
	}
	org := newOrg(t, pool, "agency")
	var fast, slow uuid.UUID
	for _, m := range []struct {
		id       *uuid.UUID
		interval int
	}{{&fast, 30}, {&slow, 60}} {
		if err := pool.QueryRow(ctx, `INSERT INTO monitors (organization_id, name, url, check_interval_seconds) VALUES ($1, 'x', 'https://example.com', $2)
			RETURNING id`, org, m.interval).Scan(m.id); err != nil {
			t.Fatal(err)
		}
		results(t, pool, *m.id, 40, 900)
	}
	now := time.Now().UTC()
	r := reports.Range{From: now.Add(-39 * 24 * time.Hour).Truncate(time.Hour), To: now, RetentionDays: 365}
	uptime := func() reports.Uptime {
		t.Helper()
		u, err := reports.ComputeUptime(ctx, pool, org, &fast, r)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	oldest := func(id uuid.UUID) time.Time {
		t.Helper()
		var at time.Time
		if err := pool.QueryRow(ctx, `SELECT min(checked_at) FROM check_results WHERE monitor_id = $1`, id).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	keep := retention.New(pool, retention.Config{}, metrics.New(), quiet)

	// No totals yet: nothing may be deleted.
	if _, err := keep.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if time.Since(oldest(fast)) < 35*24*time.Hour {
		t.Fatalf("results were deleted before their totals existed (oldest %s)", oldest(fast))
	}

	want := uptime()
	job := rollups.NewJob(pool, rollups.JobConfig{}, metrics.New(), quiet)
	catchUp(t, job)
	if _, err := keep.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	limit := now.Add(-rollups.RawRetention).Truncate(time.Hour)
	if got := oldest(fast); got.Before(limit) {
		t.Fatalf("the 30-second monitor kept a result from %s, older than %s", got, limit)
	}
	if got := oldest(slow); time.Since(got) < 35*24*time.Hour {
		t.Fatalf("the 60-second monitor lost results (oldest %s)", got)
	}
	if got := uptime(); !reflect.DeepEqual(got, want) {
		t.Fatalf("uptime over 39 days changed when old results went:\nbefore %+v\nafter  %+v", want, got)
	}

	// Rebuilding every total from scratch must not lose the ones whose results are gone.
	if _, err := pool.Exec(ctx, `UPDATE rollup_state SET through = NULL, seen_id = NULL`); err != nil {
		t.Fatal(err)
	}
	catchUp(t, job)
	if got := uptime(); !reflect.DeepEqual(got, want) {
		t.Fatalf("uptime changed after a rebuild:\nbefore %+v\nafter  %+v", want, got)
	}
}

func TestAddingUpMayTakeLongerThanTheDefaultLimit(t *testing.T) {
	f := setup(t)
	// One step adds up hours of every monitor's results, so its cost grows with the whole fleet: it must not run under the 30 s default.
	testutil.RequireLongStatement(t, f.pool, "check_rollups", "INSERT", 5*time.Minute)
	job := rollups.NewJob(f.pool, rollups.JobConfig{Now: func() time.Time { return f.now }}, metrics.New(), quiet)
	if _, err := job.Step(t.Context()); err != nil {
		t.Fatalf("step: %v", err)
	}
	if rollupCount(t, f.pool) == 0 {
		t.Fatal("nothing was added up")
	}
}

type rollupKey struct {
	monitor     uuid.UUID
	hour        time.Time
	maintenance bool
}

// wantHists adds up every successful, non-re-check result with a response time into a histogram, in Go, for each rollup row it belongs to.
func wantHists(t *testing.T, pool *pgxpool.Pool) map[rollupKey][]int32 {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT monitor_id, date_trunc('hour', checked_at AT TIME ZONE 'UTC') AT TIME ZONE 'UTC', in_maintenance, response_time_ms
		FROM check_results WHERE success AND response_time_ms IS NOT NULL AND NOT recheck`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[rollupKey][]int32{}
	for rows.Next() {
		var k rollupKey
		var ms int
		if err := rows.Scan(&k.monitor, &k.hour, &k.maintenance, &ms); err != nil {
			t.Fatal(err)
		}
		k.hour = k.hour.UTC()
		if out[k] == nil {
			out[k] = make([]int32, rollups.HistBuckets)
		}
		out[k][rollups.Bucket(ms)]++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// gotHists is every rollup row's ms_hist (nil when NULL), with its ms_count.
func gotHists(t *testing.T, pool *pgxpool.Pool) (map[rollupKey][]int32, map[rollupKey]int) {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT monitor_id, hour, in_maintenance, ms_hist, ms_count FROM check_rollups`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	hists, counts := map[rollupKey][]int32{}, map[rollupKey]int{}
	for rows.Next() {
		var k rollupKey
		var h []int32
		var n int
		if err := rows.Scan(&k.monitor, &k.hour, &k.maintenance, &h, &n); err != nil {
			t.Fatal(err)
		}
		k.hour = k.hour.UTC()
		hists[k], counts[k] = h, n
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return hists, counts
}

// sameHist reports whether a stored histogram matches the one wanted (no results with a response time: all zeros).
func sameHist(got, want []int32) bool {
	if len(got) != rollups.HistBuckets {
		return false
	}
	for i, n := range got {
		if want != nil && n != want[i] || want == nil && n != 0 {
			return false
		}
	}
	return true
}

func TestHistogramsMatchTheResults(t *testing.T) {
	f := setup(t)
	// Response times exactly on every bucket edge and one below it, plus the extremes, in one hour: the database must bucket them as Go does.
	hour := f.now.Add(-30 * time.Hour).Truncate(time.Hour)
	values := []int{0, 1_000_000}
	for _, e := range rollups.BucketEdges {
		values = append(values, e-1, e)
	}
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO check_results (monitor_id, checked_at, finished_at, success, http_status_code, response_time_ms)
		SELECT $1, $2::timestamptz + make_interval(secs => i), $2::timestamptz + make_interval(secs => i), true, 200, ms
		FROM unnest($3::integer[]) WITH ORDINALITY AS v (ms, i)`, f.monitors[0], hour.Add(5*time.Minute), values); err != nil {
		t.Fatal(err)
	}
	catchUp(t, rollups.NewJob(f.pool, rollups.JobConfig{Now: func() time.Time { return f.now }}, metrics.New(), quiet))

	want := wantHists(t, f.pool)
	got, counts := gotHists(t, f.pool)
	if len(got) < 1000 {
		t.Fatalf("only %d rollup rows", len(got))
	}
	for k, h := range got {
		if !sameHist(h, want[k]) {
			t.Fatalf("%s %s (maintenance %v): ms_hist %v, want %v", k.monitor, k.hour, k.maintenance, h, want[k])
		}
		var sum int
		for _, n := range h {
			sum += int(n)
		}
		if sum != counts[k] {
			t.Fatalf("%s %s: ms_hist adds up to %d, ms_count is %d", k.monitor, k.hour, sum, counts[k])
		}
	}
	edges := got[rollupKey{f.monitors[0], hour, false}]
	for i := range rollups.HistBuckets {
		if edges[i] == 0 {
			t.Fatalf("bucket %d is empty in the hour with every edge: %v", i, edges)
		}
	}
}

// Hours added up before ms_hist existed get one when they are recent enough for baselines, rebuilt from their results; their other totals don't
// change, older hours stay without one, and an hour whose results are already gone keeps its totals.
func TestHistogramsAreBackfilledForRecentHours(t *testing.T) {
	f := setup(t)
	cfg := rollups.JobConfig{Now: func() time.Time { return f.now }, BackfillBatch: 100}
	catchUp(t, rollups.NewJob(f.pool, cfg, metrics.New(), quiet))
	want := wantHists(t, f.pool)
	before := f.answers(t)

	// A 30-second monitor's results go after 30 days while its totals stay; here one recent hour's results are gone.
	orphan := rollupKey{f.monitors[1], f.now.Add(-3 * 24 * time.Hour).Truncate(time.Hour), false}
	if _, err := f.pool.Exec(t.Context(), `DELETE FROM check_results WHERE monitor_id = $1 AND checked_at >= $2 AND checked_at < $2::timestamptz + interval '1 hour'`,
		orphan.monitor, orphan.hour); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(t.Context(), `UPDATE check_rollups SET ms_hist = NULL`); err != nil {
		t.Fatal(err)
	}

	catchUp(t, rollups.NewJob(f.pool, cfg, metrics.New(), quiet))
	got, _ := gotHists(t, f.pool)
	cutoff := f.now.Add(-rollups.BackfillWindow).Truncate(time.Hour)
	var filled, old int
	for k, h := range got {
		switch {
		case k.monitor == orphan.monitor && k.hour.Equal(orphan.hour):
			if h != nil {
				t.Fatalf("the hour without results got ms_hist %v", h)
			}
		case k.hour.Before(cutoff):
			if h != nil {
				t.Fatalf("%s, older than the backfill window, got ms_hist", k.hour)
			}
			old++
		default:
			if !sameHist(h, want[k]) {
				t.Fatalf("%s %s: backfilled ms_hist %v, want %v", k.monitor, k.hour, h, want[k])
			}
			filled++
		}
	}
	var kept int
	if err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM check_rollups WHERE monitor_id = $1 AND hour = $2`, orphan.monitor, orphan.hour).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if kept == 0 {
		t.Fatal("the totals of the hour without results were deleted")
	}
	if filled < 500 || old < 500 {
		t.Fatalf("%d hours backfilled and %d left alone: the fixture should have plenty of both", filled, old)
	}
	// Only the orphaned hour's raw results changed, and readers use its totals, so every answer is the same.
	compare(t, before, f.answers(t))
}
