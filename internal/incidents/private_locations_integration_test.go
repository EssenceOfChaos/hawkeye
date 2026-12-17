package incidents_test

import (
	"testing"

	"github.com/google/uuid"

	"hawkeye/internal/checks"
)

// locations adds online private locations to the organization (moved to the Agency plan, which includes five) and a monitor running from them.
func (r *regional) locations(t *testing.T, names ...string) (uuid.UUID, []uuid.UUID) {
	t.Helper()
	ctx := t.Context()
	if _, err := r.e.pool.Exec(ctx, `UPDATE subscriptions SET plan_id = (SELECT id FROM plans WHERE code = 'agency') WHERE organization_id = $1`, r.e.org); err != nil {
		t.Fatal(err)
	}
	var ids []uuid.UUID
	for _, n := range names {
		var id uuid.UUID
		if err := r.e.pool.QueryRow(ctx, `INSERT INTO private_locations (organization_id, name, last_seen_at) VALUES ($1, $2, now()) RETURNING id`,
			r.e.org, n).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	var m uuid.UUID
	if err := r.e.pool.QueryRow(ctx, `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, regions, private_location_ids)
		VALUES ($1, 'Intranet', 'http://intranet.local', 60, '{us,eu}', $2) RETURNING id`, r.e.org, ids).Scan(&m); err != nil {
		t.Fatal(err)
	}
	return m, ids
}

func (r *regional) silent(t *testing.T, locs ...uuid.UUID) {
	t.Helper()
	if _, err := r.e.pool.Exec(t.Context(), `UPDATE private_locations SET last_seen_at = now() - interval '10 minutes' WHERE id = ANY($1)`, locs); err != nil {
		t.Fatal(err)
	}
}

func pl(id uuid.UUID) string { return "pl:" + id.String() }

func TestPrivateLocationsVoteLikeRegions(t *testing.T) {
	r := newRegional(t, "pro")
	m, locs := r.locations(t, "A", "B", "C")
	for _, l := range locs {
		r.record(t, m, pl(l), true)
	}
	if r.status(t, m) != "up" {
		t.Fatalf("status %s", r.status(t, m))
	}
	// One of three locations failing is that location's problem.
	r.record(t, m, pl(locs[0]), false)
	if o := r.record(t, m, pl(locs[0]), false); o.Transition != checks.NoTransition || r.incidents(t, m, "open") != 0 {
		t.Fatalf("one location of three opened an incident: %+v", o)
	}
	// A second agreeing makes the quorum.
	r.record(t, m, pl(locs[1]), false)
	if o := r.record(t, m, pl(locs[1]), false); o.Transition != checks.WentDown || r.incidents(t, m, "open") != 1 {
		t.Fatalf("two of three locations down: %+v", o)
	}
}

func TestOfflineLocationsDoNotHoldTheQuorumUp(t *testing.T) {
	r := newRegional(t, "pro")
	m, locs := r.locations(t, "A", "B", "C")
	for _, l := range locs {
		r.record(t, m, pl(l), true)
	}
	// B and C stop calling in: A alone decides, and its reports count even after its own agent has gone quiet between them.
	r.silent(t, locs[1], locs[2])
	r.record(t, m, pl(locs[0]), false)
	r.silent(t, locs[0])
	if o := r.record(t, m, pl(locs[0]), false); o.Transition != checks.WentDown || r.incidents(t, m, "open") != 1 {
		t.Fatalf("the only location reporting saw it down twice: %+v status=%s", o, r.status(t, m))
	}
}

func TestPrivateMonitorsNeverFallBackToPublicRegions(t *testing.T) {
	r := newRegional(t, "pro")
	m, locs := r.locations(t, "A")
	r.record(t, m, pl(locs[0]), true)
	r.silent(t, locs[0])
	// A stray result from a public region (a job queued before the monitor moved) decides nothing, even with every location offline.
	for range 3 {
		if o := r.record(t, m, "us", false); o.Transition != checks.NoTransition {
			t.Fatalf("a public region's result moved a private monitor: %+v", o)
		}
	}
	if r.status(t, m) != "up" || r.incidents(t, m, "open") != 0 {
		t.Fatalf("status %s with %d incidents", r.status(t, m), r.incidents(t, m, "open"))
	}
}
