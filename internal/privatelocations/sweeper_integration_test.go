package privatelocations_test

import (
	"io"
	"log/slog"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/privatelocations"
)

func (e *env) sweeper() *privatelocations.Sweeper {
	return privatelocations.NewSweeper(e.pool, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func (e *env) sweep(t *testing.T) privatelocations.SweepStats {
	t.Helper()
	st, err := e.sweeper().Sweep(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func (e *env) seen(t *testing.T, loc uuid.UUID, ago time.Duration) time.Time {
	t.Helper()
	var at time.Time
	if err := e.pool.QueryRow(t.Context(), `UPDATE private_locations SET last_seen_at = now() - make_interval(secs => $2) WHERE id = $1
		RETURNING last_seen_at`, loc, ago.Seconds()).Scan(&at); err != nil {
		t.Fatal(err)
	}
	return at
}

func (e *env) monitor(t *testing.T, org uuid.UUID, locs ...uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, private_location_ids)
		VALUES ($1, 'Intranet', 'http://intranet.local', 60, $2) RETURNING id`, org, locs).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) destination(t *testing.T, org uuid.UUID, addr string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(t.Context(), `INSERT INTO notification_settings (organization_id, channel, destination, verified_at)
		VALUES ($1, 'email', $2, now()) RETURNING id`, org, addr).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// alerts lists "event destination" for a location's deliveries, sorted.
func (e *env) alerts(t *testing.T, loc uuid.UUID) []string {
	t.Helper()
	rows, err := e.pool.Query(t.Context(), `SELECT d.event_type || ' ' || s.destination || ' ' || d.status FROM notification_deliveries d
		JOIN notification_settings s ON s.id = d.notification_setting_id
		JOIN private_location_outages o ON o.id = d.location_outage_id WHERE o.location_id = $1`, loc)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func (e *env) locationsOffline(t *testing.T, monitor uuid.UUID) bool {
	t.Helper()
	var off bool
	if err := e.pool.QueryRow(t.Context(), `SELECT locations_offline FROM monitors WHERE id = $1`, monitor).Scan(&off); err != nil {
		t.Fatal(err)
	}
	return off
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestALocationGoesOfflineAndComesBack(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	org := e.org(t, "pro")
	loc, _ := e.create(t, org, "Office")
	mon := e.monitor(t, org, loc.ID)
	e.destination(t, org, "ops@example.com")
	// A destination routed to a tag no monitor on the location carries hears nothing.
	tagged := e.destination(t, org, "client@example.com")
	var tag uuid.UUID
	if err := e.pool.QueryRow(ctx, `INSERT INTO tags (organization_id, name) VALUES ($1, 'client') RETURNING id`, org).Scan(&tag); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE notification_settings SET monitor_scope = 'tags' WHERE id = $1;`, tagged); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO notification_setting_tags (setting_id, tag_id) VALUES ($1, $2)`, tagged, tag); err != nil {
		t.Fatal(err)
	}

	e.seen(t, loc.ID, 10*time.Second)
	if st := e.sweep(t); st.WentOffline != 0 || st.CameBack != 0 {
		t.Fatalf("online location: %+v", st)
	}
	if e.locationsOffline(t, mon) {
		t.Fatal("monitor shows offline while its location is online")
	}

	last := e.seen(t, loc.ID, 2*time.Minute)
	if st := e.sweep(t); st.WentOffline != 1 {
		t.Fatalf("silent location: %+v, want it offline", st)
	}
	var since time.Time
	var outages int
	if err := e.pool.QueryRow(ctx, `SELECT l.offline_since, (SELECT count(*) FROM private_location_outages o WHERE o.location_id = l.id AND o.ended_at IS NULL
		AND o.started_at = l.last_seen_at) FROM private_locations l WHERE l.id = $1`, loc.ID).Scan(&since, &outages); err != nil {
		t.Fatal(err)
	}
	if !since.Equal(last) || outages != 1 {
		t.Fatalf("offline since %v with %d open outages, want %v and 1 starting when it was last seen", since, outages, last)
	}
	if got, want := e.alerts(t, loc.ID), []string{"location_offline ops@example.com pending"}; !equal(got, want) {
		t.Fatalf("alerts %v, want %v", got, want)
	}
	if !e.locationsOffline(t, mon) {
		t.Fatal("monitor whose only location is offline doesn't show it")
	}

	// Sweeping again changes nothing.
	if st := e.sweep(t); st.WentOffline != 0 || st.CameBack != 0 {
		t.Fatalf("second sweep: %+v", st)
	}
	if got := e.alerts(t, loc.ID); len(got) != 1 {
		t.Fatalf("second sweep alerted again: %v", got)
	}

	// A destination added during the outage was never told it went offline, so it isn't told it is back.
	e.destination(t, org, "late@example.com")
	e.seen(t, loc.ID, 0)
	if st := e.sweep(t); st.CameBack != 1 {
		t.Fatalf("location calling in again: %+v, want it back", st)
	}
	var open int
	var ended time.Time
	if err := e.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM private_location_outages WHERE location_id = $1 AND ended_at IS NULL),
		(SELECT max(ended_at) FROM private_location_outages WHERE location_id = $1)`, loc.ID).Scan(&open, &ended); err != nil {
		t.Fatal(err)
	}
	if open != 0 || ended.Before(last) {
		t.Fatalf("%d outages still open, ended %v", open, ended)
	}
	if got, want := e.alerts(t, loc.ID), []string{"location_offline ops@example.com pending", "location_online ops@example.com pending"}; !equal(got, want) {
		t.Fatalf("alerts %v, want %v", got, want)
	}
	if e.locationsOffline(t, mon) {
		t.Fatal("monitor still shows offline after its location came back")
	}
}

func TestQuietOfflineLocations(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	org := e.org(t, "agency")
	e.destination(t, org, "ops@example.com")

	// Never connected: waiting for its agent, not offline.
	waiting, _ := e.create(t, org, "Waiting")
	e.monitor(t, org, waiting.ID)

	// No monitor runs from it, or only a paused one: offline, but nobody is alerted.
	spare, _ := e.create(t, org, "Spare")
	e.seen(t, spare.ID, 5*time.Minute)
	paused, _ := e.create(t, org, "Paused")
	if _, err := e.pool.Exec(ctx, `UPDATE monitors SET enabled = false WHERE id = $1`, e.monitor(t, org, paused.ID)); err != nil {
		t.Fatal(err)
	}
	e.seen(t, paused.ID, 5*time.Minute)

	// Beyond the plan: its checks don't run, so its silence isn't news.
	over, _ := e.create(t, org, "Over")
	e.monitor(t, org, over.ID)
	if _, err := e.pool.Exec(ctx, `UPDATE private_locations SET over_plan = true WHERE id = $1`, over.ID); err != nil {
		t.Fatal(err)
	}
	e.seen(t, over.ID, 5*time.Minute)

	if st := e.sweep(t); st.WentOffline != 3 {
		t.Fatalf("%+v, want spare, paused and over offline", st)
	}
	var since *time.Time
	if err := e.pool.QueryRow(ctx, `SELECT offline_since FROM private_locations WHERE id = $1`, waiting.ID).Scan(&since); err != nil {
		t.Fatal(err)
	}
	if since != nil {
		t.Fatal("a location that never connected was marked offline")
	}
	for _, l := range []uuid.UUID{waiting.ID, spare.ID, paused.ID, over.ID} {
		if got := e.alerts(t, l); len(got) != 0 {
			t.Fatalf("location %s alerted: %v", l, got)
		}
	}
}

func TestSweepersShareTheWork(t *testing.T) {
	e := newEnv(t)
	org := e.org(t, "agency")
	e.destination(t, org, "ops@example.com")
	var locs []uuid.UUID
	for _, name := range []string{"A", "B", "C", "D", "E"} {
		l, _ := e.create(t, org, name)
		e.monitor(t, org, l.ID)
		e.seen(t, l.ID, 3*time.Minute)
		locs = append(locs, l.ID)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	total := 0
	for range 4 {
		wg.Go(func() {
			st, err := e.sweeper().Sweep(t.Context())
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			total += st.WentOffline
			mu.Unlock()
		})
	}
	wg.Wait()
	if rest := e.sweep(t); total+rest.WentOffline != len(locs) {
		t.Fatalf("%d went offline across sweepers (+%d after), want %d", total, rest.WentOffline, len(locs))
	}
	for _, l := range locs {
		if got := e.alerts(t, l); len(got) != 1 {
			t.Fatalf("location %s: %v, want one alert", l, got)
		}
	}
}

func TestDeletingAnOfflineLocationEndsItsOutageQuietly(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	org := e.org(t, "pro")
	loc, _ := e.create(t, org, "Office")
	mon := e.monitor(t, org, loc.ID)
	e.destination(t, org, "ops@example.com")
	e.seen(t, loc.ID, 2*time.Minute)
	if st := e.sweep(t); st.WentOffline != 1 {
		t.Fatalf("%+v", st)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE monitors SET deleted_at = now() WHERE id = $1`, mon); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Delete(ctx, org, loc.ID); err != nil {
		t.Fatal(err)
	}
	var open int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM private_location_outages WHERE location_id = $1 AND ended_at IS NULL`, loc.ID).Scan(&open); err != nil {
		t.Fatal(err)
	}
	if open != 0 {
		t.Fatal("the deleted location's outage is still open")
	}
	if got, want := e.alerts(t, loc.ID), []string{"location_offline ops@example.com skipped"}; !equal(got, want) {
		t.Fatalf("alerts %v, want %v", got, want)
	}
	if st := e.sweep(t); st != (privatelocations.SweepStats{}) {
		t.Fatalf("sweep after delete: %+v", st)
	}
}
