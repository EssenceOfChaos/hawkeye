package heartbeats_test

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/checks"
	"hawkeye/internal/heartbeats"
	"hawkeye/internal/incidents"
	"hawkeye/internal/monitors"
	"hawkeye/internal/plans"
	"hawkeye/internal/results"
	"hawkeye/internal/testutil"
	"hawkeye/internal/validation"
)

type env struct {
	t        *testing.T
	pool     *pgxpool.Pool
	svc      *heartbeats.Service
	sweeper  *heartbeats.Sweeper
	monitors *monitors.Service
	org      uuid.UUID
}

func newEnv(t *testing.T) (*env, func(q string, args ...any)) {
	t.Helper()
	pool := testutil.NewPool(t)
	store := results.NewStore(pool, heartbeats.Thresholds, incidents.Engine{})
	e := &env{t: t, pool: pool, svc: heartbeats.NewService(pool, store), sweeper: heartbeats.NewSweeper(pool, store, heartbeats.SweeperConfig{}, slog.New(slog.NewTextHandler(io.Discard, nil))),
		monitors: monitors.NewService(pool, plans.NewService("http://app.test"))}
	if err := pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&e.org); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO notification_settings (organization_id, channel, destination, verified_at) VALUES ($1, 'email', 'ops@example.com', now())`, e.org); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), q, args...); err != nil {
			t.Fatal(err)
		}
	}
	return e, exec
}

func intPtr(v int) *int { return &v }

// heartbeat creates a heartbeat monitor expected hourly with ten minutes' grace (the Free plan allows periods from five minutes).
func (e *env) heartbeat(name string) monitors.Monitor {
	e.t.Helper()
	m, err := e.monitors.Create(e.t.Context(), e.org, monitors.CreateInput{Type: monitors.TypeHeartbeat, Name: name,
		CheckIntervalSeconds: intPtr(3600), GraceSeconds: intPtr(600)})
	if err != nil {
		e.t.Fatal(err)
	}
	return m
}

func (e *env) get(id uuid.UUID) monitors.Monitor {
	e.t.Helper()
	m, err := e.monitors.Get(e.t.Context(), e.org, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return m
}

func (e *env) ping(token string, p heartbeats.Ping) bool {
	e.t.Helper()
	if p.Method == "" {
		p.Method, p.SourceIP = "GET", "203.0.113.7"
	}
	counted, err := e.svc.Ping(e.t.Context(), token, p)
	if err != nil {
		e.t.Fatal(err)
	}
	return counted
}

func (e *env) sweep() heartbeats.SweepStats {
	e.t.Helper()
	st, err := e.sweeper.Tick(e.t.Context())
	if err != nil {
		e.t.Fatal(err)
	}
	return st
}

func TestHeartbeatLifecycle(t *testing.T) {
	e, exec := newEnv(t)
	m := e.heartbeat("Nightly backup")
	if m.Type != monitors.TypeHeartbeat || m.Heartbeat == nil || len(m.Heartbeat.PingToken) != 22 || m.Heartbeat.GraceSeconds != 600 ||
		m.Heartbeat.DueBy != nil || m.CurrentStatus != checks.StatusUnknown || m.URL != "" {
		t.Fatalf("new heartbeat: %+v %+v", m, m.Heartbeat)
	}
	token := m.Heartbeat.PingToken
	exec(`UPDATE ping_intake SET gap_ended_at = now() - interval '1 day'`)
	if err := heartbeats.MarkIntake(t.Context(), e.pool); err != nil {
		t.Fatal(err)
	}

	// Waiting for the first ping: never missed, however long it takes.
	exec(`UPDATE monitors SET created_at = now() - interval '30 days' WHERE id = $1`, m.ID)
	if st := e.sweep(); st.Missed != 0 {
		t.Fatalf("a heartbeat waiting for its first ping was missed: %+v", st)
	}

	if !e.ping(token, heartbeats.Ping{}) {
		t.Fatal("ping not counted")
	}
	got := e.get(m.ID)
	if got.CurrentStatus != checks.StatusUp || got.Heartbeat.LastPingAt == nil || got.Heartbeat.DueBy == nil {
		t.Fatalf("after the first ping: %+v %+v", got, got.Heartbeat)
	}
	if d := got.Heartbeat.DueBy.Sub(*got.Heartbeat.LastPingAt); d != 70*time.Minute {
		t.Fatalf("due a period plus grace after the ping, got %v", d)
	}

	// The job stops: once the deadline passes, the sweep records a missed run, opens an incident and queues the alert.
	exec(`UPDATE monitors SET last_ping_at = now() - interval '2 hours', ping_deadline = now() - interval '50 minutes' WHERE id = $1`, m.ID)
	exec(`UPDATE check_results SET checked_at = now() - interval '2 hours', finished_at = now() - interval '2 hours' WHERE monitor_id = $1`, m.ID)
	if st := e.sweep(); st.Missed != 1 {
		t.Fatalf("sweep: %+v", st)
	}
	var cause, summary string
	var started, deadline time.Time
	q := e.pool
	if err := q.QueryRow(t.Context(), `SELECT i.cause_category, i.summary, i.started_at FROM incidents i WHERE monitor_id = $1 AND status = 'open'`, m.ID).
		Scan(&cause, &summary, &started); err != nil {
		t.Fatal(err)
	}
	if err := q.QueryRow(t.Context(), `SELECT ping_deadline FROM monitors WHERE id = $1`, m.ID).Scan(&deadline); err != nil {
		t.Fatal(err)
	}
	if cause != heartbeats.CatMissed || summary[:13] != "No ping since" || time.Since(started) < 49*time.Minute {
		t.Fatalf("incident: %s %q started %v", cause, summary, started)
	}
	// The next missed run is a period after the deadline that was missed.
	if d := time.Until(deadline); d < 9*time.Minute || d > 11*time.Minute {
		t.Fatalf("next deadline in %v", d)
	}
	if n := count(t, e, `SELECT count(*) FROM notification_deliveries WHERE monitor_id = $1 OR incident_id IN (SELECT id FROM incidents WHERE monitor_id = $1)`, m.ID); n != 1 {
		t.Fatalf("outage deliveries: %d", n)
	}
	if st := e.sweep(); st.Missed != 0 {
		t.Fatalf("missed twice in one period: %+v", st)
	}

	// A ping resolves the incident.
	e.ping(token, heartbeats.Ping{})
	if got := e.get(m.ID); got.CurrentStatus != checks.StatusUp {
		t.Fatalf("after recovering: %s", got.CurrentStatus)
	}
	if n := count(t, e, `SELECT count(*) FROM incidents WHERE monitor_id = $1 AND status = 'open'`, m.ID); n != 0 {
		t.Fatal("the incident is still open")
	}

	// The job reports a failure itself: an incident at once, with the exit status.
	e.ping(token, heartbeats.Ping{Fail: true, ExitStatus: intPtr(3), Method: "POST", SourceIP: "203.0.113.7", Body: "disk full\x00", UserAgent: "curl/8\n"})
	if err := q.QueryRow(t.Context(), `SELECT cause_category, summary FROM incidents WHERE monitor_id = $1 AND status = 'open'`, m.ID).Scan(&cause, &summary); err != nil {
		t.Fatal(err)
	}
	if cause != heartbeats.CatJobFailed || summary != "The job exited with status 3" {
		t.Fatalf("failure incident: %s %q", cause, summary)
	}

	// Paused: logged, not counted.
	if _, err := e.monitors.SetEnabled(t.Context(), e.org, m.ID, false); err != nil {
		t.Fatal(err)
	}
	if e.ping(token, heartbeats.Ping{}) {
		t.Fatal("a paused heartbeat counted a ping")
	}
	if got := e.get(m.ID); got.CurrentStatus != checks.StatusDown {
		t.Fatalf("a ping changed a paused heartbeat: %s", got.CurrentStatus)
	}
	// Resuming gives the job a full period and the grace time.
	resumed, err := e.monitors.SetEnabled(t.Context(), e.org, m.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Until(*resumed.Heartbeat.DueBy); d < 69*time.Minute || d > 71*time.Minute {
		t.Fatalf("due %v after resuming", d)
	}

	pings, err := e.svc.Pings(t.Context(), e.org, m.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(pings) != 4 || !pings[0].Ignored || pings[1].Kind != "fail" || *pings[1].ExitStatus != 3 || *pings[1].Body != "disk full" ||
		*pings[1].UserAgent != "curl/8" || pings[3].SourceIP != "203.0.113.7" {
		t.Fatalf("ping log: %+v", pings)
	}
	if _, err := e.svc.Pings(t.Context(), uuid.New(), m.ID, 10); !errors.Is(err, heartbeats.ErrNotFound) {
		t.Fatalf("another organization read the ping log: %v", err)
	}

	for _, bad := range []string{"", "short", "AAAAAAAAAAAAAAAAAAAAAA", token + "x", "AAAAAAAAAAAAAAAAAAAA/."} {
		if _, err := e.svc.Ping(t.Context(), bad, heartbeats.Ping{Method: "GET", SourceIP: "203.0.113.7"}); !errors.Is(err, heartbeats.ErrNotFound) {
			t.Errorf("token %q: %v", bad, err)
		}
	}

	// A new address replaces the old one; deleting the monitor turns its address off.
	rotated, err := e.monitors.RotatePingToken(t.Context(), e.org, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Ping(t.Context(), token, heartbeats.Ping{Method: "GET", SourceIP: "203.0.113.7"}); !errors.Is(err, heartbeats.ErrNotFound) {
		t.Fatalf("the old address still works: %v", err)
	}
	e.ping(rotated.Heartbeat.PingToken, heartbeats.Ping{})
	if err := e.monitors.Delete(t.Context(), e.org, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Ping(t.Context(), rotated.Heartbeat.PingToken, heartbeats.Ping{Method: "GET", SourceIP: "203.0.113.7"}); !errors.Is(err, heartbeats.ErrNotFound) {
		t.Fatalf("a deleted monitor's address still works: %v", err)
	}
}

// HawkEye's own downtime must never be reported as the customer's job having missed a run.
func TestIntakeGapNeverBlamesTheJob(t *testing.T) {
	e, exec := newEnv(t)
	m := e.heartbeat("Queue worker")
	e.ping(m.Heartbeat.PingToken, heartbeats.Ping{})
	exec(`UPDATE monitors SET last_ping_at = now() - interval '2 hours', ping_deadline = now() - interval '50 minutes' WHERE id = $1`, m.ID)

	// The API has not marked the intake for five minutes: it may be down right now, so nothing is decided.
	exec(`UPDATE ping_intake SET seen_at = now() - interval '5 minutes', gap_ended_at = now() - interval '1 day'`)
	if st := e.sweep(); !st.IntakeDown || st.Missed != 0 {
		t.Fatalf("sweep while the intake is down: %+v", st)
	}
	// It comes back. The job's ping may have been lost in the gap, so it gets a full period (and grace) from the end of the gap.
	if err := heartbeats.MarkIntake(t.Context(), e.pool); err != nil {
		t.Fatal(err)
	}
	if st := e.sweep(); st.Missed != 0 || st.Postponed != 1 {
		t.Fatalf("sweep after the gap: %+v", st)
	}
	got := e.get(m.ID)
	if got.CurrentStatus != checks.StatusUp {
		t.Fatalf("status after the gap: %s", got.CurrentStatus)
	}
	if d := time.Until(*got.Heartbeat.DueBy); d < 69*time.Minute || d > 71*time.Minute {
		t.Fatalf("due %v after the gap", d)
	}
	// A gap long before the last ping changes nothing.
	exec(`UPDATE ping_intake SET gap_ended_at = now() - interval '1 day'`)
	exec(`UPDATE monitors SET ping_deadline = now() - interval '1 minute' WHERE id = $1`, m.ID)
	if st := e.sweep(); st.Missed != 1 {
		t.Fatalf("a real miss after an old gap: %+v", st)
	}
}

func TestPingLogKeepsTheLatest(t *testing.T) {
	e, _ := newEnv(t)
	m := e.heartbeat("Busy job")
	for range heartbeats.KeptPings + 5 {
		e.ping(m.Heartbeat.PingToken, heartbeats.Ping{})
	}
	if n := count(t, e, `SELECT count(*) FROM heartbeat_pings WHERE monitor_id = $1`, m.ID); n != heartbeats.KeptPings {
		t.Fatalf("kept %d pings", n)
	}
}

func TestHeartbeatSettings(t *testing.T) {
	e, _ := newEnv(t)
	ctx := t.Context()
	for name, in := range map[string]monitors.CreateInput{
		"a url":           {Type: "heartbeat", Name: "x", URL: "https://example.com"},
		"regions":         {Type: "heartbeat", Name: "x", Regions: []string{"primary"}},
		"headers":         {Type: "heartbeat", Name: "x", Headers: []checks.Header{{Name: "X-A", Value: "b"}}},
		"short grace":     {Type: "heartbeat", Name: "x", GraceSeconds: intPtr(30)},
		"long period":     {Type: "heartbeat", Name: "x", CheckIntervalSeconds: intPtr(31 * 86400)},
		"slow threshold":  {Type: "heartbeat", Name: "x", SlowThresholdMs: intPtr(500)},
		"an unknown type": {Type: "tcp", Name: "x", URL: "https://example.com"},
	} {
		var ve *validation.Error
		if _, err := e.monitors.Create(ctx, e.org, in); !errors.As(err, &ve) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Heartbeats are exempt from the plan's minimum interval: Free (five minutes for checks) watches a job that runs every minute.
	if m, err := e.monitors.Create(ctx, e.org, monitors.CreateInput{Type: "heartbeat", Name: "x", CheckIntervalSeconds: intPtr(60)}); err != nil ||
		m.CheckIntervalSeconds != 60 || m.EffectiveCheckIntervalSeconds != 60 {
		t.Fatalf("a one-minute job on Free: %v %+v", err, m)
	}
	// Defaults: daily, with an hour's grace. A weekly job is fine.
	m, err := e.monitors.Create(ctx, e.org, monitors.CreateInput{Type: "heartbeat", Name: "Daily"})
	if err != nil || m.CheckIntervalSeconds != 86400 || m.Heartbeat.GraceSeconds != 3600 {
		t.Fatalf("defaults: %v %+v", err, m)
	}
	if _, err := e.monitors.Create(ctx, e.org, monitors.CreateInput{Type: "heartbeat", Name: "Weekly", CheckIntervalSeconds: intPtr(7 * 86400)}); err != nil {
		t.Fatal(err)
	}
	site, err := e.monitors.Create(ctx, e.org, monitors.CreateInput{Name: "Site", URL: "https://example.com"})
	if err != nil || site.Type != monitors.TypeHTTP || site.Heartbeat != nil {
		t.Fatalf("website monitor: %v %+v", err, site)
	}
	if _, err := e.monitors.Update(ctx, e.org, site.ID, monitors.UpdateInput{GraceSeconds: intPtr(600)}); err == nil {
		t.Fatal("a website monitor took a grace time")
	}

	// Changing the period moves the deadline (from the last ping).
	e.ping(m.Heartbeat.PingToken, heartbeats.Ping{})
	upd, err := e.monitors.Update(ctx, e.org, m.ID, monitors.UpdateInput{CheckIntervalSeconds: intPtr(7200), GraceSeconds: intPtr(300)})
	if err != nil {
		t.Fatal(err)
	}
	if d := upd.Heartbeat.DueBy.Sub(*upd.Heartbeat.LastPingAt); d != 125*time.Minute {
		t.Fatalf("deadline after the edit: %v", d)
	}

	// Bulk "set interval" is for website checks: it leaves a heartbeat's period alone.
	if _, err := e.monitors.Bulk(ctx, e.org, monitors.BulkInput{MonitorIDs: []uuid.UUID{m.ID, site.ID}, Action: monitors.BulkSetInterval,
		CheckIntervalSeconds: intPtr(600)}); err != nil {
		t.Fatal(err)
	}
	if e.get(m.ID).CheckIntervalSeconds != 7200 || e.get(site.ID).CheckIntervalSeconds != 600 {
		t.Fatal("bulk set_interval changed a heartbeat")
	}
	// The scheduler never picks a heartbeat up.
	if n := count(t, e, `SELECT count(*) FROM monitors WHERE kind = 'heartbeat' AND next_check_at <> 'infinity'`); n != 0 {
		t.Fatalf("%d heartbeats are due for a check", n)
	}
}

func count(t *testing.T, e *env, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(t.Context(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A ping updates the monitor row more than once in its transaction, so, like recording a website check, it needs KEY SHARE on the organization part
// way through (PostgreSQL re-checks foreign keys on a row's second update). A status page save holds the organization and then needs KEY SHARE on the
// monitor; the ping must hold the monitor with FOR NO KEY UPDATE so the two can't deadlock (see results.Store.Record).
func TestPingDoesNotDeadlockWithAStatusPageSave(t *testing.T) {
	e, _ := newEnv(t)
	m := e.heartbeat("Backups")
	ctx := t.Context()
	var pageID uuid.UUID
	if err := e.pool.QueryRow(ctx, `INSERT INTO status_pages (organization_id, slug, title, published) VALUES ($1, 'acme', 'Acme', true) RETURNING id`, e.org).Scan(&pageID); err != nil {
		t.Fatal(err)
	}
	page, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Rollback(t.Context())
	if _, err := page.Exec(ctx, `SELECT 1 FROM organizations WHERE id = $1 FOR UPDATE`, e.org); err != nil {
		t.Fatal(err)
	}

	pinged := make(chan error, 1)
	go func() {
		_, err := e.svc.Ping(t.Context(), m.Heartbeat.PingToken, heartbeats.Ping{Method: "GET"})
		pinged <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var waiting int
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the ping never waited for the organization")
		}
		time.Sleep(20 * time.Millisecond)
	}

	inserted := make(chan error, 1)
	go func() {
		_, err := page.Exec(ctx, `INSERT INTO status_page_monitors (page_id, monitor_id, position) VALUES ($1, $2, 0)`, pageID, m.ID)
		inserted <- err
	}()
	select {
	case err := <-inserted:
		if err != nil {
			t.Fatalf("status page save: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the status page save is stuck behind the ping")
	}
	if err := page.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-pinged:
		if err != nil {
			t.Fatalf("ping: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the ping never finished")
	}
}

// A heartbeat on a cron schedule is due at its next run plus the grace time: after a ping, after a miss, after an edit and after resuming.
func TestScheduledHeartbeats(t *testing.T) {
	e, exec := newEnv(t)
	ctx := t.Context()
	str := func(v string) *string { return &v }
	for name, in := range map[string]monitors.CreateInput{
		"a bad expression":     {Type: "heartbeat", Name: "x", Schedule: str("0 9 * *")},
		"an unknown time zone": {Type: "heartbeat", Name: "x", Schedule: str("0 9 * * *"), Timezone: str("Mars/Olympus")},
		"a zone, no schedule":  {Type: "heartbeat", Name: "x", Timezone: str("Europe/London")},
		"never runs":           {Type: "heartbeat", Name: "x", Schedule: str("0 0 30 2 *")},
		"on a website":         {Name: "x", URL: "https://example.com", Schedule: str("0 9 * * *")},
	} {
		var ve *validation.Error
		if _, err := e.monitors.Create(ctx, e.org, in); !errors.As(err, &ve) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Every minute is allowed on Free, and the interval keeps the shortest gap.
	if m, err := e.monitors.Create(ctx, e.org, monitors.CreateInput{Type: "heartbeat", Name: "x", Schedule: str("* * * * *")}); err != nil || m.CheckIntervalSeconds != 60 {
		t.Fatalf("every minute: %v %+v", err, m)
	}

	m, err := e.monitors.Create(ctx, e.org, monitors.CreateInput{Type: "heartbeat", Name: "Weekday report", Schedule: str(" 0  9 * * 1-5 "),
		Timezone: str("America/New_York"), GraceSeconds: intPtr(1800), CheckIntervalSeconds: intPtr(600)})
	if err != nil {
		t.Fatal(err)
	}
	hb := m.Heartbeat
	if *hb.Schedule != "0 9 * * 1-5" || *hb.Timezone != "America/New_York" || m.CheckIntervalSeconds != 86400 || hb.DueBy != nil {
		t.Fatalf("created: %+v %+v", m, hb)
	}
	ny, _ := time.LoadLocation("America/New_York")
	// The next run is a weekday's 9:00, after the given time. Callers read the clock before the step they check, so a run that comes up meanwhile counts.
	weekday9 := func(what string, at *time.Time, after time.Time) {
		t.Helper()
		if at == nil {
			t.Fatalf("%s: no next run", what)
		}
		l := at.In(ny)
		if l.Weekday() == time.Saturday || l.Weekday() == time.Sunday || l.Hour() != 9 || l.Minute() != 0 || !at.After(after) {
			t.Fatalf("%s: next run %v, want a weekday's 9:00 after %v", what, l, after.In(ny))
		}
	}

	before := time.Now()
	e.ping(hb.PingToken, heartbeats.Ping{})
	got := e.get(m.ID).Heartbeat
	weekday9("after a ping", got.NextExpectedAt, before)
	if got.DueBy.Sub(*got.NextExpectedAt) != 30*time.Minute {
		t.Fatalf("due %v, next run %v", got.DueBy, got.NextExpectedAt)
	}

	// A miss: the next deadline is the following run (a weekday at 9:00), not a day after the miss.
	exec(`UPDATE ping_intake SET gap_ended_at = now() - interval '1 day'`)
	if err := heartbeats.MarkIntake(ctx, e.pool); err != nil {
		t.Fatal(err)
	}
	// The last ping is 10 minutes past an hour, about 12 hours ago. Never "exactly 12 hours ago": in the last 30 seconds of an hour that would be an
	// early ping for the next hour (cronschedule's earlyPing), and the hourly check below would then fairly expect the run after that.
	exec(`UPDATE monitors SET last_ping_at = date_trunc('hour', now()) - interval '11 hours 50 minutes', ping_deadline = now() - interval '1 minute' WHERE id = $1`, m.ID)
	before = time.Now()
	if st := e.sweep(); st.Missed != 1 {
		t.Fatalf("sweep %+v", st)
	}
	got = e.get(m.ID).Heartbeat
	// The deadline is ahead, but its run can be up to the grace time ago: between 9:00 and 9:30 on a weekday, that is today's.
	weekday9("after a miss", got.NextExpectedAt, before.Add(-30*time.Minute))

	// The same at any time of day: a daily run 10 minutes ago, with 30 minutes' grace, is still the one expected after an earlier miss.
	run := time.Now().UTC().Truncate(time.Minute).Add(-10 * time.Minute)
	inGrace, err := e.monitors.Create(ctx, e.org, monitors.CreateInput{Type: "heartbeat", Name: "In its grace time",
		Schedule: str(fmt.Sprintf("%d %d * * *", run.Minute(), run.Hour())), GraceSeconds: intPtr(1800)})
	if err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE monitors SET last_ping_at = now() - interval '12 hours', ping_deadline = now() - interval '1 minute' WHERE id = $1`, inGrace.ID)
	if st := e.sweep(); st.Missed != 1 {
		t.Fatalf("sweep %+v", st)
	}
	if n := e.get(inGrace.ID).Heartbeat.NextExpectedAt; n == nil || !n.Equal(run) {
		t.Fatalf("a run in its grace time: next run %v, want %v", n, run)
	}

	// Edits: another schedule, then back to a period, each counted from the last ping.
	upd, err := e.monitors.Update(ctx, e.org, m.ID, monitors.UpdateInput{Schedule: monitors.Nullable[string]{Set: true, Value: str("@hourly")}})
	if err != nil {
		t.Fatal(err)
	}
	if n := upd.Heartbeat.NextExpectedAt; n == nil || n.Minute() != 0 || n.Sub(*upd.Heartbeat.LastPingAt) > time.Hour || upd.CheckIntervalSeconds != 3600 ||
		*upd.Heartbeat.Timezone != "America/New_York" {
		t.Fatalf("hourly: %+v %+v", upd, upd.Heartbeat)
	}
	upd, err = e.monitors.Update(ctx, e.org, m.ID, monitors.UpdateInput{Schedule: monitors.Nullable[string]{Set: true}, CheckIntervalSeconds: intPtr(7200)})
	if err != nil {
		t.Fatal(err)
	}
	if upd.Heartbeat.Schedule != nil || upd.Heartbeat.Timezone != nil || upd.Heartbeat.DueBy.Sub(*upd.Heartbeat.LastPingAt) != 150*time.Minute {
		t.Fatalf("back to a period: %+v", upd.Heartbeat)
	}

	// Resuming, single and in bulk: due at the next run after now. (Going back to a period dropped the time zone, so it is sent again.)
	if _, err := e.monitors.Update(ctx, e.org, m.ID, monitors.UpdateInput{Schedule: monitors.Nullable[string]{Set: true, Value: str("0 9 * * 1-5")},
		Timezone: monitors.Nullable[string]{Set: true, Value: str("America/New_York")}}); err != nil {
		t.Fatal(err)
	}
	for _, bulk := range []bool{false, true} {
		if _, err := e.monitors.SetEnabled(ctx, e.org, m.ID, false); err != nil {
			t.Fatal(err)
		}
		exec(`UPDATE monitors SET ping_deadline = now() - interval '3 days' WHERE id = $1`, m.ID)
		before = time.Now()
		if bulk {
			if _, err := e.monitors.Bulk(ctx, e.org, monitors.BulkInput{MonitorIDs: []uuid.UUID{m.ID}, Action: monitors.BulkResume}); err != nil {
				t.Fatal(err)
			}
		} else if _, err := e.monitors.SetEnabled(ctx, e.org, m.ID, true); err != nil {
			t.Fatal(err)
		}
		got = e.get(m.ID).Heartbeat
		weekday9(fmt.Sprintf("after resuming (bulk %v)", bulk), got.NextExpectedAt, before)
	}
}

// A job that pings /start gets run times, and an alert when a run starts and doesn't finish within its maximum run time.
func TestRunTimes(t *testing.T) {
	e, exec := newEnv(t)
	ctx := t.Context()
	m := e.heartbeat("Nightly backup") // hourly, 10 minutes' grace
	token := m.Heartbeat.PingToken
	exec(`UPDATE ping_intake SET gap_ended_at = now() - interval '1 day'`)
	if err := heartbeats.MarkIntake(ctx, e.pool); err != nil {
		t.Fatal(err)
	}
	lastResult := func() (cat *string, ms *int) {
		t.Helper()
		if err := e.pool.QueryRow(ctx, `SELECT error_category, response_time_ms FROM check_results WHERE monitor_id = $1 ORDER BY id DESC LIMIT 1`, m.ID).
			Scan(&cat, &ms); err != nil {
			t.Fatal(err)
		}
		return cat, ms
	}

	// A start counts as checking in, records no result, and gives the run the grace time (no maximum set) to finish.
	if !e.ping(token, heartbeats.Ping{Start: true}) {
		t.Fatal("start not counted")
	}
	hb := e.get(m.ID).Heartbeat
	if hb.RunningSince == nil || hb.LastPingAt == nil || hb.DueBy.Sub(*hb.RunningSince) != 10*time.Minute || hb.NextExpectedAt != nil {
		t.Fatalf("after a start: %+v", hb)
	}
	if n := count(t, e, `SELECT count(*) FROM check_results WHERE monitor_id = '`+m.ID.String()+`'`); n != 0 {
		t.Fatalf("a start recorded %d results", n)
	}

	// The finish records the run time as the result's response time, and in the ping log.
	exec(`UPDATE monitors SET run_started_at = now() - interval '90 seconds' WHERE id = $1`, m.ID)
	e.ping(token, heartbeats.Ping{})
	if cat, ms := lastResult(); cat != nil || ms == nil || *ms < 90000 || *ms > 95000 {
		t.Fatalf("run time %v %v", cat, ms)
	}
	got := e.get(m.ID)
	if got.CurrentStatus != checks.StatusUp || got.Heartbeat.RunningSince != nil || got.Heartbeat.NextExpectedAt == nil {
		t.Fatalf("after the finish: %+v %+v", got, got.Heartbeat)
	}
	log, err := e.svc.Pings(ctx, e.org, m.ID, 2)
	if err != nil || len(log) != 2 || log[0].Kind != "success" || log[0].RunMs == nil || log[1].Kind != "start" || log[1].RunMs != nil {
		t.Fatalf("ping log %+v %v", log, err)
	}
	// A finish with no start, or after a start older than a week, has no run time.
	e.ping(token, heartbeats.Ping{})
	if _, ms := lastResult(); ms != nil {
		t.Fatalf("a finish with no start was timed: %d", *ms)
	}
	e.ping(token, heartbeats.Ping{Start: true})
	exec(`UPDATE monitors SET run_started_at = now() - interval '8 days' WHERE id = $1`, m.ID)
	e.ping(token, heartbeats.Ping{})
	if _, ms := lastResult(); ms != nil {
		t.Fatalf("a stale start was timed: %d", *ms)
	}

	// A maximum run time replaces the grace time, and an edit during a run keeps the run's deadline.
	if _, err := e.monitors.Update(ctx, e.org, m.ID, monitors.UpdateInput{MaxRunSeconds: monitors.Nullable[int]{Set: true, Value: intPtr(300)}}); err != nil {
		t.Fatal(err)
	}
	e.ping(token, heartbeats.Ping{Start: true})
	upd, err := e.monitors.Update(ctx, e.org, m.ID, monitors.UpdateInput{GraceSeconds: intPtr(1200)})
	if err != nil {
		t.Fatal(err)
	}
	if hb := upd.Heartbeat; *hb.MaxRunSeconds != 300 || hb.DueBy.Sub(*hb.RunningSince) != 5*time.Minute {
		t.Fatalf("an edit during a run: %+v", hb)
	}

	// Too long: a failed result and an incident; the start is cleared and the next run is due.
	exec(`UPDATE monitors SET run_started_at = now() - interval '6 minutes', ping_deadline = now() - interval '1 minute' WHERE id = $1`, m.ID)
	if st := e.sweep(); st.TooLong != 1 || st.Missed != 0 {
		t.Fatalf("sweep %+v", st)
	}
	got = e.get(m.ID)
	if cat, _ := lastResult(); cat == nil || *cat != heartbeats.CatRunTooLong || got.CurrentStatus != checks.StatusDown || got.Heartbeat.RunningSince != nil ||
		!got.Heartbeat.DueBy.After(time.Now()) {
		t.Fatalf("too long: %v %+v %+v", cat, got, got.Heartbeat)
	}
	var summary, incCat string
	if err := e.pool.QueryRow(ctx, `SELECT summary, cause_category FROM incidents WHERE monitor_id = $1 AND status = 'open'`, m.ID).Scan(&summary, &incCat); err != nil {
		t.Fatal(err)
	}
	if incCat != heartbeats.CatRunTooLong || !strings.Contains(summary, "didn't finish within 5 minutes") {
		t.Fatalf("incident %q %q", incCat, summary)
	}
	// A start doesn't resolve it; the run's finish does.
	e.ping(token, heartbeats.Ping{Start: true})
	if e.get(m.ID).CurrentStatus != checks.StatusDown {
		t.Fatal("a start resolved the incident")
	}
	e.ping(token, heartbeats.Ping{})
	if e.get(m.ID).CurrentStatus != checks.StatusUp {
		t.Fatal("the finish didn't resolve the incident")
	}

	// Paused: a start is logged and ignored. Resuming forgets a run left from before the pause.
	e.ping(token, heartbeats.Ping{Start: true})
	if _, err := e.monitors.SetEnabled(ctx, e.org, m.ID, false); err != nil {
		t.Fatal(err)
	}
	if e.ping(token, heartbeats.Ping{Start: true}) {
		t.Fatal("a start on a paused heartbeat counted")
	}
	res, err := e.monitors.SetEnabled(ctx, e.org, m.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Heartbeat.RunningSince != nil || res.Heartbeat.NextExpectedAt == nil {
		t.Fatalf("resumed: %+v", res.Heartbeat)
	}
}
