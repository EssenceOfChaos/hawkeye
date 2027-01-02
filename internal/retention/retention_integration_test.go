package retention_test

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/metrics"
	"hawkeye/internal/retention"
	"hawkeye/internal/testutil"
)

type env struct {
	pool *pgxpool.Pool
}

func newEnv(t *testing.T) *env { return &env{pool: testutil.NewPoolSize(t, 10)} }

func (e *env) org(t *testing.T, plan, status string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	e.pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&id)
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO subscriptions (organization_id, plan_id, status) SELECT $1, id, $3 FROM plans WHERE code = $2`, id, plan, status); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) monitor(t *testing.T, org uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	e.pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds) VALUES ($1, 'm', 'https://example.com', 300) RETURNING id`, org).Scan(&id)
	return id
}

// results inserts n results aged `days` days.
func (e *env) results(t *testing.T, m uuid.UUID, n, days int) {
	t.Helper()
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO check_results (monitor_id, checked_at, finished_at, success)
		SELECT $1, now() - make_interval(days => $3) - make_interval(secs => g), now(), true FROM generate_series(1, $2) g`, m, n, days); err != nil {
		t.Fatal(err)
	}
}

func (e *env) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(t.Context(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *env) job(batch int) *retention.Job {
	return retention.New(e.pool, retention.Config{Batch: batch, Pause: 0}, metrics.New(), slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func (e *env) resultsOf(t *testing.T, m uuid.UUID) int {
	return e.count(t, `SELECT count(*) FROM check_results WHERE monitor_id = $1`, m)
}

func TestResultsAreKeptPerPlanWindow(t *testing.T) {
	e := newEnv(t)
	free, pro := e.monitor(t, e.org(t, "free", "active")), e.monitor(t, e.org(t, "pro", "active"))
	for _, m := range []uuid.UUID{free, pro} {
		e.results(t, m, 10, 3)   // inside every window
		e.results(t, m, 10, 10)  // beyond free (7d), inside pro (90d)
		e.results(t, m, 10, 100) // beyond pro
	}
	st, err := e.job(1000).RunOnce(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if e.resultsOf(t, free) != 10 || e.resultsOf(t, pro) != 20 || st.CheckResults != 20+10 {
		t.Fatalf("free=%d pro=%d stats=%+v", e.resultsOf(t, free), e.resultsOf(t, pro), st)
	}
	if again, _ := e.job(1000).RunOnce(t.Context()); again.CheckResults != 0 {
		t.Fatalf("a second pass must be a no-op: %+v", again)
	}
}

func TestDowngradeShrinksTheWindowButKeepsMonitors(t *testing.T) {
	e := newEnv(t)
	org := e.org(t, "pro", "active")
	m1, m2 := e.monitor(t, org), e.monitor(t, org)
	e.results(t, m1, 5, 30)
	e.pool.Exec(t.Context(), `INSERT INTO incidents (monitor_id, started_at) VALUES ($1, now() - interval '40 days')`, m2) // open

	e.job(100).RunOnce(t.Context())
	if e.resultsOf(t, m1) != 5 {
		t.Fatal("pro keeps 30-day-old results")
	}
	e.pool.Exec(t.Context(), `UPDATE subscriptions SET status = 'canceled'`) // falls back to the 7-day free window
	e.job(100).RunOnce(t.Context())
	if e.resultsOf(t, m1) != 0 {
		t.Fatal("after downgrade results beyond 7 days are removed")
	}
	if e.count(t, `SELECT count(*) FROM monitors WHERE deleted_at IS NULL`) != 2 {
		t.Fatal("a downgrade must never delete monitors")
	}
	if e.count(t, `SELECT count(*) FROM incidents WHERE status = 'open'`) != 1 {
		t.Fatal("an unresolved incident must never be deleted")
	}
}

func TestOnlyOldResolvedIncidentsAreRemoved(t *testing.T) {
	e := newEnv(t)
	org := e.org(t, "free", "active")
	m := e.monitor(t, org)
	var oldResolved, recentResolved, oldOpen uuid.UUID
	ins := func(startedAgo, resolvedAgo string, dest *uuid.UUID) {
		q := `INSERT INTO incidents (monitor_id, started_at, resolved_at, status)
			VALUES ($1, now() - $2::interval, CASE WHEN $3::text = '' THEN NULL ELSE now() - $3::interval END, CASE WHEN $3::text = '' THEN 'open' ELSE 'resolved' END) RETURNING id`
		if err := e.pool.QueryRow(t.Context(), q, m, startedAgo, resolvedAgo).Scan(dest); err != nil {
			t.Fatal(err)
		}
	}
	ins("31 days", "30 days", &oldResolved)
	ins("2 days", "1 day", &recentResolved)
	// An open incident is never removed; it needs its own monitor because only one may be open per monitor.
	m2 := e.monitor(t, org)
	e.pool.QueryRow(t.Context(), `INSERT INTO incidents (monitor_id, started_at) VALUES ($1, now() - interval '60 days') RETURNING id`, m2).Scan(&oldOpen)
	// Deliveries belong to the incident and go with it.
	var sid uuid.UUID
	e.pool.QueryRow(t.Context(), `INSERT INTO notification_settings (organization_id, channel, destination, verified_at) VALUES ($1,'email','a@example.com', now()) RETURNING id`, org).Scan(&sid)
	e.pool.Exec(t.Context(), `INSERT INTO notification_deliveries (incident_id, notification_setting_id, event_type) VALUES ($1,$2,'outage')`, oldResolved, sid)

	st, _ := e.job(100).RunOnce(t.Context())
	if st.Incidents != 1 {
		t.Fatalf("%+v", st)
	}
	for id, want := range map[uuid.UUID]int{oldResolved: 0, recentResolved: 1, oldOpen: 1} {
		if got := e.count(t, `SELECT count(*) FROM incidents WHERE id = $1`, id); got != want {
			t.Errorf("incident %s: have %d want %d", id, got, want)
		}
	}
	if e.count(t, `SELECT count(*) FROM notification_deliveries`) != 0 {
		t.Fatal("deliveries of a removed incident must go with it")
	}
}

func TestLiveMonitorsSurviveEvenWhenAllHistoryAgesOut(t *testing.T) {
	e := newEnv(t)
	m := e.monitor(t, e.org(t, "free", "active"))
	e.results(t, m, 20, 200)
	e.job(100).RunOnce(t.Context())
	if e.resultsOf(t, m) != 0 || e.count(t, `SELECT count(*) FROM monitors WHERE id = $1 AND deleted_at IS NULL`, m) != 1 {
		t.Fatal("the monitor must remain")
	}
}

func TestDeletedMonitorsArePurgedAfterGrace(t *testing.T) {
	e := newEnv(t)
	org := e.org(t, "pro", "active")
	recent, old, live := e.monitor(t, org), e.monitor(t, org), e.monitor(t, org)
	e.pool.Exec(t.Context(), `UPDATE monitors SET deleted_at = now() - interval '5 days' WHERE id = $1`, recent)
	e.pool.Exec(t.Context(), `UPDATE monitors SET deleted_at = now() - interval '40 days' WHERE id = $1`, old)
	e.results(t, old, 5, 1)

	st, _ := e.job(100).RunOnce(t.Context())
	if st.Monitors != 1 {
		t.Fatalf("%+v", st)
	}
	if e.count(t, `SELECT count(*) FROM monitors WHERE id = $1`, old) != 0 || e.resultsOf(t, old) != 0 {
		t.Fatal("old deleted monitor and its data should be purged")
	}
	if e.count(t, `SELECT count(*) FROM monitors WHERE id IN ($1, $2)`, recent, live) != 2 {
		t.Fatal("recently deleted and live monitors must remain")
	}
}

func TestBatchingDeletesEverythingInSmallStatements(t *testing.T) {
	e := newEnv(t)
	m := e.monitor(t, e.org(t, "free", "active"))
	e.results(t, m, 1050, 30)
	e.results(t, m, 7, 1)
	st, err := e.job(100).RunOnce(t.Context())
	if err != nil || st.CheckResults != 1050 || e.resultsOf(t, m) != 7 {
		t.Fatalf("%+v %v remaining=%d", st, err, e.resultsOf(t, m))
	}
}

func TestOnlyOnePassRunsAtATime(t *testing.T) {
	e := newEnv(t)
	m := e.monitor(t, e.org(t, "free", "active"))
	e.results(t, m, 5, 30)

	holder, err := e.pool.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Release()
	var got bool
	holder.QueryRow(t.Context(), `SELECT pg_try_advisory_lock(1213680466)`).Scan(&got)
	if !got {
		t.Fatal("could not take the lock")
	}
	st, err := e.job(100).RunOnce(t.Context())
	if err != nil || !st.Skipped || e.resultsOf(t, m) != 5 {
		t.Fatalf("a pass must skip while another holds the lock: %+v %v", st, err)
	}
	holder.Exec(t.Context(), `SELECT pg_advisory_unlock(1213680466)`)
	if st, _ := e.job(100).RunOnce(t.Context()); st.Skipped || st.CheckResults != 5 {
		t.Fatalf("after release it runs: %+v", st)
	}
	// The job must release its own lock so the next pass is not blocked.
	if st, _ := e.job(100).RunOnce(t.Context()); st.Skipped {
		t.Fatal("lock leaked")
	}
}

func TestExpiredCredentialsAreTidied(t *testing.T) {
	e := newEnv(t)
	var uid uuid.UUID
	e.pool.QueryRow(t.Context(), `INSERT INTO users (email, password_hash) VALUES ('a@example.com','x') RETURNING id`).Scan(&uid)
	e.pool.Exec(t.Context(), `INSERT INTO sessions (user_id, token_hash, expires_at) VALUES ($1,'\x01', now() - interval '1 hour'), ($1,'\x02', now() + interval '1 day')`, uid)
	e.pool.Exec(t.Context(), `INSERT INTO password_reset_tokens (user_id, token_hash, expires_at, used_at) VALUES
		($1,'\x03', now() - interval '10 days', NULL), ($1,'\x04', now() + interval '1 hour', NULL), ($1,'\x05', now() + interval '1 hour', now() - interval '9 days')`, uid)
	st, _ := e.job(100).RunOnce(t.Context())
	if st.Sessions != 1 || st.Tokens != 2 {
		t.Fatalf("%+v", st)
	}
	if e.count(t, `SELECT count(*) FROM sessions`) != 1 || e.count(t, `SELECT count(*) FROM password_reset_tokens`) != 1 {
		t.Fatal("valid sessions and live tokens must remain")
	}
}

func TestUnconfirmedWaitlistSignUpsAreDroppedWhenTheirLinkExpires(t *testing.T) {
	e := newEnv(t)
	e.pool.Exec(t.Context(), `INSERT INTO waitlist_entries (feature, email, confirm_token_hash, confirm_expires_at, confirmed_at) VALUES
		('status_page_subscribers', 'expired@example.com', '\x01', now() - interval '1 minute', NULL),
		('status_page_subscribers', 'pending@example.com', '\x02', now() + interval '1 day', NULL),
		('status_page_subscribers', 'confirmed@example.com', NULL, NULL, now() - interval '30 days')`)
	st, _ := e.job(100).RunOnce(t.Context())
	if st.Tokens != 1 {
		t.Fatalf("%+v", st)
	}
	if n := e.count(t, `SELECT count(*) FROM waitlist_entries WHERE email <> 'expired@example.com'`); n != 2 || e.count(t, `SELECT count(*) FROM waitlist_entries`) != 2 {
		t.Fatal("pending and confirmed sign-ups stay")
	}
}

func TestCanceledPassStopsPromptly(t *testing.T) {
	e := newEnv(t)
	m := e.monitor(t, e.org(t, "free", "active"))
	e.results(t, m, 300, 30)
	ctx, cancel := t.Context(), func() {}
	_ = cancel
	j := retention.New(e.pool, retention.Config{Batch: 10, Pause: 20 * time.Millisecond}, metrics.New(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	c2, stop := contextWithTimeout(ctx, 100*time.Millisecond)
	defer stop()
	start := time.Now()
	j.RunOnce(c2)
	if time.Since(start) > 2*time.Second {
		t.Fatal("cancellation not honored")
	}
	if e.resultsOf(t, m) == 0 {
		t.Fatal("the pass should have been interrupted before finishing")
	}
}

func TestOldBillingEventsAreTrimmedByStatus(t *testing.T) {
	e := newEnv(t)
	ins := func(id, status, age string) {
		if _, err := e.pool.Exec(t.Context(), `INSERT INTO billing_webhook_events (provider_event_id, event_type, event_created_at, status, payload, received_at)
			VALUES ($1, 'customer.subscription.updated', now(), $2, '{}', now() - $3::interval)`, id, status, age); err != nil {
			t.Fatal(err)
		}
	}
	ins("old_processed", "processed", "100 days")
	ins("old_ignored", "ignored", "100 days")
	ins("recent_processed", "processed", "10 days")
	ins("old_failed", "failed", "100 days") // failed events are kept longer for investigation
	ins("very_old_failed", "failed", "200 days")
	ins("old_pending", "received", "100 days") // unprocessed events are never trimmed
	st, err := e.job(100).RunOnce(t.Context())
	if err != nil || st.BillingEvents != 3 {
		t.Fatalf("%+v %v", st, err)
	}
	var remaining []string
	rows, _ := e.pool.Query(t.Context(), `SELECT provider_event_id FROM billing_webhook_events ORDER BY provider_event_id`)
	for rows.Next() {
		var id string
		rows.Scan(&id)
		remaining = append(remaining, id)
	}
	rows.Close()
	want := []string{"old_failed", "old_pending", "recent_processed"}
	if len(remaining) != 3 || remaining[0] != want[0] || remaining[1] != want[1] || remaining[2] != want[2] {
		t.Fatalf("remaining %v, want %v", remaining, want)
	}
}

func TestSecurityLogIsKeptForAYear(t *testing.T) {
	e := newEnv(t)
	org := e.org(t, "agency", "active")
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO audit_events (organization_id, action, actor_type, occurred_at)
		VALUES ($1, 'monitor.created', 'user', now() - interval '366 days'), ($1, 'monitor.deleted', 'user', now() - interval '364 days')`, org); err != nil {
		t.Fatal(err)
	}
	st, err := e.job(1).RunOnce(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if st.AuditEvents != 1 {
		t.Fatalf("removed %d events, want the one older than a year", st.AuditEvents)
	}
	if n := e.count(t, `SELECT count(*) FROM audit_events WHERE action = 'monitor.deleted'`); n != 1 {
		t.Fatalf("the event from 364 days ago went too: %d left", n)
	}
}

// A failure snapshot's body excerpt is cleared 30 days after its incident resolved, on every plan; the snapshot itself stays with the incident.
func TestSnapshotExcerptsAreClearedAfterThirtyDays(t *testing.T) {
	e := newEnv(t)
	org := e.org(t, "agency", "active") // a year of history: the incidents themselves stay
	snap := func(startedAgo, resolvedAgo string) uuid.UUID {
		m := e.monitor(t, org)
		var id uuid.UUID
		if err := e.pool.QueryRow(t.Context(), `INSERT INTO incidents (monitor_id, started_at, resolved_at, status)
			VALUES ($1, now() - $2::interval, CASE WHEN $3::text = '' THEN NULL ELSE now() - $3::interval END,
				CASE WHEN $3::text = '' THEN 'open' ELSE 'resolved' END) RETURNING id`, m, startedAgo, resolvedAgo).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(t.Context(), `INSERT INTO incident_snapshots (incident_id, checked_at, region, facts, body_excerpt)
			VALUES ($1, now(), 'primary', '{}', 'sealed')`, id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	old, recent, open := snap("32 days", "31 days"), snap("3 days", "2 days"), snap("60 days", "")
	st, err := e.job(100).RunOnce(t.Context())
	if err != nil || st.Excerpts != 1 || st.Incidents != 0 {
		t.Fatalf("%v %+v", err, st)
	}
	for id, kept := range map[uuid.UUID]bool{old: false, recent: true, open: true} {
		if got := e.count(t, `SELECT count(*) FROM incident_snapshots WHERE incident_id = $1 AND body_excerpt IS NOT NULL`, id); got != map[bool]int{true: 1}[kept] {
			t.Errorf("incident %s: excerpt kept %d, want kept=%v", id, got, kept)
		}
	}
	if e.count(t, `SELECT count(*) FROM incident_snapshots WHERE incident_id = $1 AND body_cleared_at IS NOT NULL`, old) != 1 {
		t.Fatal("the cleared snapshot should say when")
	}
}

func TestPurgingDeletedMonitorsMayTakeLongerThanTheDefaultLimit(t *testing.T) {
	e := newEnv(t)
	m := e.monitor(t, e.org(t, "pro", "active"))
	if _, err := e.pool.Exec(t.Context(), `UPDATE monitors SET deleted_at = now() - interval '400 days' WHERE id = $1`, m); err != nil {
		t.Fatal(err)
	}
	// Each deleted monitor takes its whole history with it, so the purge must not run under the 30 s default.
	testutil.RequireLongStatement(t, e.pool, "monitors", "DELETE", 5*time.Minute)
	if _, err := e.job(100).RunOnce(t.Context()); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM monitors WHERE id = $1`, m); n != 0 {
		t.Fatalf("the deleted monitor is still there")
	}
}

func TestADeletedMonitorsHistoryGoesInBoundedBatchesBeforeTheMonitor(t *testing.T) {
	e := newEnv(t)
	m := e.monitor(t, e.org(t, "pro", "active"))
	e.results(t, m, 300, 1)
	if _, err := e.pool.Exec(t.Context(), `UPDATE monitors SET deleted_at = now() - interval '400 days' WHERE id = $1`, m); err != nil {
		t.Fatal(err)
	}
	// A result removed by the monitor's cascade (a trigger nested in the monitor delete) means the whole history went in one statement, which for
	// hundreds of monitors with a year of results can outlast any limit and then never make progress.
	if _, err := e.pool.Exec(t.Context(), `CREATE FUNCTION no_cascaded_results() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF pg_trigger_depth() > 1 THEN RAISE EXCEPTION 'check results deleted by the monitor cascade'; END IF;
			RETURN OLD;
		END $$;
		CREATE TRIGGER no_cascaded_results BEFORE DELETE ON check_results FOR EACH ROW EXECUTE FUNCTION no_cascaded_results()`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.job(100).RunOnce(t.Context()); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if n := e.resultsOf(t, m); n != 0 {
		t.Fatalf("%d results left", n)
	}
	if n := e.count(t, `SELECT count(*) FROM monitors WHERE id = $1`, m); n != 0 {
		t.Fatal("the deleted monitor is still there")
	}
}

func TestAIAnalysisVotesOlderThanAYearAreRemoved(t *testing.T) {
	e := newEnv(t)
	org := e.org(t, "pro", "active")
	var user uuid.UUID
	if err := e.pool.QueryRow(t.Context(), `INSERT INTO users (email, password_hash) VALUES ('v@example.com', 'x') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO ai_analysis_feedback (organization_id, user_id, requested_at, helpful, created_at)
		VALUES ($1, $2, now(), true, now() - interval '366 days'), ($1, $2, now() - interval '1 day', true, now() - interval '10 days')`, org, user); err != nil {
		t.Fatal(err)
	}
	st, err := e.job(100).RunOnce(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM ai_analysis_feedback`); n != 1 || st.AIFeedback != 1 {
		t.Fatalf("left %d, removed %d", n, st.AIFeedback)
	}
}

// An import's details (preview, credentials, result) are cleared a day after the preview expires; the row, with its gap counts, is kept 13
// months.
func TestImportDetailsClearedAndRowsKept(t *testing.T) {
	e := newEnv(t)
	org := e.org(t, "free", "active")
	insert := func(age string) uuid.UUID {
		var id uuid.UUID
		if err := e.pool.QueryRow(t.Context(), `INSERT INTO imports (organization_id, source, preview, secrets, result, gaps, created_at, expires_at)
			VALUES ($1, 'uptimerobot', '{"items": []}', 'enc:v1:x', '{"created": []}', '{"ping": {"items": 2}}', now() - $2::interval,
			now() - $2::interval + interval '24 hours') RETURNING id`, org, age).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	fresh, old, ancient := insert("1 hour"), insert("49 hours"), insert("14 months")
	st, err := e.job(1000).RunOnce(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM imports WHERE id = $1 AND preview IS NOT NULL AND secrets IS NOT NULL`, fresh); n != 1 {
		t.Error("a fresh import lost its details")
	}
	if n := e.count(t, `SELECT count(*) FROM imports WHERE id = $1 AND preview IS NULL AND secrets IS NULL AND result IS NULL
		AND details_cleared_at IS NOT NULL AND gaps->'ping'->>'items' = '2' AND source = 'uptimerobot'`, old); n != 1 {
		t.Error("an import two days old should keep only its source, dates and gaps")
	}
	if n := e.count(t, `SELECT count(*) FROM imports WHERE id = $1`, ancient); n != 0 {
		t.Error("an import over 13 months old should be gone")
	}
	if st.ImportDetails != 1 || st.Imports != 1 {
		t.Errorf("stats: %+v", st)
	}
}

// packedDays adds a packed day of two results (internal/packed) for each of the given ages in whole days.
func (e *env) packedDays(t *testing.T, m uuid.UUID, ages ...int) {
	t.Helper()
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO check_results_packed (monitor_id, day, region, n, hours, ids, at_ms, at_us)
		SELECT $1, (now() AT TIME ZONE 'UTC')::date - age, 'primary', 2, array_fill(2, ARRAY[25]), '{1,2}', '{0,1}', '{0,0}' FROM unnest($2::int[]) age`, m, ages); err != nil {
		t.Fatal(err)
	}
}

func (e *env) packedOf(t *testing.T, m uuid.UUID) int {
	return e.count(t, `SELECT count(*) FROM check_results_packed WHERE monitor_id = $1`, m)
}

// Packed days follow the same windows as results, a whole UTC day at a time: the day the cutoff falls in stays until all of it is past.
func TestPackedDaysAreKeptPerPlanWindow(t *testing.T) {
	e := newEnv(t)
	agency := e.org(t, "agency", "active")
	free, pro, slow, fast := e.monitor(t, e.org(t, "free", "active")), e.monitor(t, e.org(t, "pro", "active")), e.monitor(t, agency), e.monitor(t, agency)
	if _, err := e.pool.Exec(t.Context(), `UPDATE monitors SET check_interval_seconds = 30 WHERE id = $1`, fast); err != nil {
		t.Fatal(err)
	}
	for _, m := range []uuid.UUID{free, pro, slow, fast} {
		e.packedDays(t, m, 4, 7, 8, 30, 31, 90, 91, 365, 366)
	}
	// Individual results of a monitor checked more often than once a minute go after 30 days, but not before their hourly totals exist.
	if _, err := e.job(3).RunOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := e.packedOf(t, fast); got != 8 {
		t.Fatalf("the 30-second monitor has %d packed days before its totals exist, want 8", got)
	}
	if _, err := e.pool.Exec(t.Context(), `UPDATE rollup_state SET through = date_trunc('hour', now())`); err != nil {
		t.Fatal(err)
	}
	st, err := e.job(3).RunOnce(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		m    uuid.UUID
		want int
	}{{"free, 7 days", free, 2}, {"pro, 90 days", pro, 6}, {"agency, a year", slow, 8}, {"agency at 30 seconds, 30 days", fast, 4}} {
		if got := e.packedOf(t, c.m); got != c.want {
			t.Errorf("%s: %d packed days left, want %d", c.name, got, c.want)
		}
	}
	if st.PackedDays != 4 {
		t.Errorf("the second pass removed %d packed days, want 4", st.PackedDays)
	}
}

// On a plan that keeps individual results for 30 days (Enterprise), that holds however seldom a monitor is checked, and only once the hourly
// totals, which stay for the plan's two years, exist.
func TestIndividualResultsGoAfterThePlansDays(t *testing.T) {
	e := newEnv(t)
	big := e.monitor(t, e.org(t, "enterprise", "active")) // checked every 5 minutes
	agency := e.monitor(t, e.org(t, "agency", "active"))
	for _, m := range []uuid.UUID{big, agency} {
		e.packedDays(t, m, 4, 29, 32, 300, 729, 732)
		e.results(t, m, 2, 1)
		e.results(t, m, 3, 31)
		for _, days := range []int{1, 31, 300, 729, 732} {
			if _, err := e.pool.Exec(t.Context(), `INSERT INTO check_rollups (monitor_id, hour, in_maintenance, checks, successes, ms_sum, ms_count)
				VALUES ($1, date_trunc('hour', now() - make_interval(days => $2)), false, 1, 1, 0, 0)`, m, days); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, m := range []uuid.UUID{big, agency} {
		// A day's total stays until the whole UTC day is past the cutoff.
		for _, days := range []int{2, 300, 729, 732} {
			if _, err := e.pool.Exec(t.Context(), `INSERT INTO check_rollup_days (monitor_id, day, in_maintenance, checks, successes, ms_sum, ms_count)
				VALUES ($1, (now() AT TIME ZONE 'UTC')::date - $2::int, false, 1, 1, 0, 0)`, m, days); err != nil {
				t.Fatal(err)
			}
		}
	}
	dayTotals := func(m uuid.UUID) int {
		return e.count(t, `SELECT count(*) FROM check_rollup_days WHERE monitor_id = $1`, m)
	}
	totals := func(m uuid.UUID) int {
		return e.count(t, `SELECT count(*) FROM check_rollups WHERE monitor_id = $1`, m)
	}

	if _, err := e.job(3).RunOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := e.packedOf(t, big); got != 5 || e.resultsOf(t, big) != 5 {
		t.Fatalf("%d packed days and %d results left before the totals exist, want 5 and 5", got, e.resultsOf(t, big))
	}
	if _, err := e.pool.Exec(t.Context(), `UPDATE rollup_state SET through = date_trunc('hour', now())`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.job(3).RunOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := e.packedOf(t, big); got != 2 || e.resultsOf(t, big) != 2 || totals(big) != 4 {
		t.Errorf("Enterprise: %d packed days, %d results and %d totals, want 2, 2 and 4", got, e.resultsOf(t, big), totals(big))
	}
	if got := e.packedOf(t, agency); got != 4 || e.resultsOf(t, agency) != 5 || totals(agency) != 3 {
		t.Errorf("Agency: %d packed days, %d results and %d totals, want 4, 5 and 3", got, e.resultsOf(t, agency), totals(agency))
	}
	if dayTotals(big) != 3 || dayTotals(agency) != 2 {
		t.Errorf("daily totals left: Enterprise %d, Agency %d, want 3 and 2", dayTotals(big), dayTotals(agency))
	}
}

// Like its results, a deleted monitor's packed days go in batches before the monitor, not by its cascade.
func TestADeletedMonitorsPackedDaysGoBeforeTheMonitor(t *testing.T) {
	e := newEnv(t)
	old := e.monitor(t, e.org(t, "pro", "active"))
	e.packedDays(t, old, 4, 5, 6, 7, 8)
	if _, err := e.pool.Exec(t.Context(), `UPDATE monitors SET deleted_at = now() - interval '40 days' WHERE id = $1`, old); err != nil {
		t.Fatal(err)
	}
	st, err := e.job(2).RunOnce(t.Context())
	if err != nil || st.PackedDays != 5 || st.Monitors != 1 || e.packedOf(t, old) != 0 {
		t.Fatalf("%+v, %v", st, err)
	}
}
