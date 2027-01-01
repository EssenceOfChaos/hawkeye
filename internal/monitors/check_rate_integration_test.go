package monitors_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/monitors"
	"hawkeye/internal/plans"
	"hawkeye/internal/regions"
	"hawkeye/internal/testutil"
)

// setupRate is setup on a plan that allows limit checks a minute, with three regions to check from. No plan has such a limit yet
// (docs/plan-fifteen-second-checks.md), so this test database's Agency plan is given one.
func setupRate(t *testing.T, limit int) (*monitors.Service, *pgxpool.Pool, uuid.UUID) {
	t.Helper()
	_, pool, org := setup(t, "agency", "active")
	if _, err := pool.Exec(t.Context(), `UPDATE plans SET max_checks_per_minute = $1 WHERE code = 'agency'`, limit); err != nil {
		t.Fatal(err)
	}
	set, err := regions.Parse("us,eu,ap")
	if err != nil {
		t.Fatal(err)
	}
	return monitors.NewService(pool, plans.NewService("http://app.test"), monitors.WithSecretBox(testutil.SecretBox()), monitors.WithRegions(set)), pool, org
}

// rateErr fails unless err is the check rate limit, and returns it.
func rateErr(t *testing.T, err error) *plans.LimitError {
	t.Helper()
	var le *plans.LimitError
	if !errors.As(err, &le) || le.Kind != plans.LimitCheckRate {
		t.Fatalf("want the checks-a-minute limit, got %v", err)
	}
	return le
}

func every(name string, seconds int, from ...string) monitors.CreateInput {
	in := newIn(name)
	in.CheckIntervalSeconds, in.Regions = &seconds, from
	return in
}

func TestCreateStopsAtTheCheckRate(t *testing.T) {
	svc, _, org := setupRate(t, 5)
	if _, err := svc.Create(t.Context(), org, every("Three places", 60, "us", "eu", "ap")); err != nil { // 3 a minute
		t.Fatal(err)
	}
	_, err := svc.Create(t.Context(), org, every("Too much", 30, "us", "eu")) // 4 more
	if le := rateErr(t, err); le.Limit != 5 || le.Used != 7 {
		t.Fatalf("limit %d, used %d", le.Limit, le.Used)
	}
	if _, total, err := svc.List(t.Context(), org, monitors.ListFilter{Limit: 10}); err != nil || total != 1 {
		t.Fatalf("%d monitors after a refusal (%v): nothing may be saved", total, err)
	}
	if _, err := svc.Create(t.Context(), org, every("Fits exactly", 30, "us")); err != nil { // 2 more: 5
		t.Fatal(err)
	}
	// Paused monitors and heartbeats cost no checks.
	paused := every("Paused", 30, "us", "eu", "ap")
	paused.Paused = true
	if _, err := svc.Create(t.Context(), org, paused); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(t.Context(), org, monitors.CreateInput{Type: monitors.TypeHeartbeat, Name: "Job", CheckIntervalSeconds: ptr(60)}); err != nil {
		t.Fatal(err)
	}
}

func TestEditsStopAtTheCheckRate(t *testing.T) {
	svc, _, org := setupRate(t, 3)
	m, err := svc.Create(t.Context(), org, every("Site", 60, "us", "eu"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{CheckIntervalSeconds: ptr(30)})
	rateErr(t, err)
	_, err = svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{CheckIntervalSeconds: ptr(30), Regions: &[]string{"us", "eu", "ap"}})
	rateErr(t, err)
	if got, _ := svc.Get(t.Context(), org, m.ID); got.CheckIntervalSeconds != 60 || len(got.Regions) != 2 {
		t.Fatalf("a refused edit changed the monitor: %d s, %v", got.CheckIntervalSeconds, got.Regions)
	}
	if _, err := svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{Regions: &[]string{"us", "eu", "ap"}}); err != nil { // exactly 3
		t.Fatal(err)
	}
}

// An account already over its limit (it was lowered) keeps running, and may make any change that doesn't add checks.
func TestOverTheCheckRateOnlyMoreIsRefused(t *testing.T) {
	svc, pool, org := setupRate(t, 10)
	m, err := svc.Create(t.Context(), org, every("Site", 30, "us", "eu", "ap")) // 6 a minute
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE plans SET max_checks_per_minute = 2 WHERE code = 'agency'`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{Name: ptr("Renamed"), CheckIntervalSeconds: ptr(30)}); err != nil {
		t.Fatalf("an edit that adds no checks: %v", err)
	}
	if _, err := svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{CheckIntervalSeconds: ptr(60)}); err != nil { // 3: still over, but less
		t.Fatalf("slowing down: %v", err)
	}
	_, err = svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{CheckIntervalSeconds: ptr(45)})
	rateErr(t, err)
}

func TestResumingStopsAtTheCheckRate(t *testing.T) {
	svc, _, org := setupRate(t, 3)
	var ids []uuid.UUID
	for _, name := range []string{"A", "B"} {
		m, err := svc.Create(t.Context(), org, every(name, 60, "us", "eu"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.SetEnabled(t.Context(), org, m.ID, false); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, m.ID)
	}
	_, err := svc.Bulk(t.Context(), org, monitors.BulkInput{Action: monitors.BulkResume, MonitorIDs: ids})
	rateErr(t, err)
	if _, err := svc.SetEnabled(t.Context(), org, ids[0], true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetEnabled(t.Context(), org, ids[0], true); err != nil {
		t.Fatalf("resuming one that runs already: %v", err)
	}
	_, err = svc.SetEnabled(t.Context(), org, ids[1], true)
	rateErr(t, err)
	if m, _ := svc.Get(t.Context(), org, ids[1]); m.Enabled {
		t.Fatal("a refused resume resumed it")
	}
}

func TestBulkIntervalStopsAtTheCheckRate(t *testing.T) {
	svc, _, org := setupRate(t, 3)
	a, err := svc.Create(t.Context(), org, every("A", 60, "us"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.Create(t.Context(), org, every("B", 60, "us"))
	if err != nil {
		t.Fatal(err)
	}
	set := func(seconds int, ids ...uuid.UUID) error {
		_, err := svc.Bulk(t.Context(), org, monitors.BulkInput{Action: monitors.BulkSetInterval, MonitorIDs: ids, CheckIntervalSeconds: &seconds})
		return err
	}
	rateErr(t, set(30, a.ID, b.ID)) // 4
	if err := set(30, a.ID); err != nil {
		t.Fatal(err)
	}
}

// Two people adding monitors at once can't both take the last of the limit.
func TestTheCheckRateHoldsUnderConcurrency(t *testing.T) {
	svc, pool, org := setupRate(t, 4)
	slow, err := svc.Create(t.Context(), org, every("Slow", 120, "us"))
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 6)
	for i := range errs {
		wg.Go(func() {
			if i == 0 { // an edit beside the creates: both lock the organization
				_, errs[i] = svc.Update(t.Context(), org, slow.ID, monitors.UpdateInput{CheckIntervalSeconds: ptr(60)})
				return
			}
			_, errs[i] = svc.Create(t.Context(), org, every("Site", 60, "us"))
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			rateErr(t, err)
		}
	}
	u, err := plans.NewService("http://app.test").Usage(t.Context(), pool, org)
	if err != nil || u.ChecksPerMinute > 4 {
		t.Fatalf("%d checks a minute, limit 4 (%v)", u.ChecksPerMinute, err)
	}
}

// Without a limit on the plan, as today, nothing is refused.
func TestPlansWithoutACheckRate(t *testing.T) {
	_, pool, _ := setup(t, "agency", "active")
	var limited int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM plans WHERE max_checks_per_minute IS NOT NULL`).Scan(&limited); err != nil || limited != 0 {
		t.Fatalf("%d plans limit checks a minute (%v)", limited, err)
	}
}
