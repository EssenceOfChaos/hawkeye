package monitors_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/monitors"
	"hawkeye/internal/plans"
	"hawkeye/internal/regions"
	"hawkeye/internal/testutil"
)

func location(t *testing.T, pool *pgxpool.Pool, org uuid.UUID, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO private_locations (organization_id, name) VALUES ($1, $2) RETURNING id`, org, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestPrivateMonitorsAcceptInternalTargets(t *testing.T) {
	svc, pool, org := setup(t, "agency", "active")
	loc := location(t, pool, org, "Office")
	on := []uuid.UUID{loc}

	for _, tc := range []struct {
		name string
		in   monitors.CreateInput
		url  string
	}{
		{"single-label name and port", monitors.CreateInput{URL: "http://intranet:8080/health"}, "http://intranet:8080/health"},
		{"private address", monitors.CreateInput{URL: "https://10.0.0.5/status"}, "https://10.0.0.5/status"},
		{"name under .internal", monitors.CreateInput{URL: "https://API.corp.internal"}, "https://api.corp.internal"},
		{"loopback on the agent's host", monitors.CreateInput{URL: "http://localhost:9000"}, "http://localhost:9000"},
		{"tcp on any port", monitors.CreateInput{Type: monitors.TypeTCP, URL: "db.lan", TCPPort: ptr(15432)}, "db.lan"},
		{"dns with a private answer", monitors.CreateInput{Type: monitors.TypeDNS, URL: "printer", DNSExpected: ptr("192.168.1.20")}, "printer"},
		{"workflow step", monitors.CreateInput{Type: monitors.TypeWorkflow, Steps: []monitors.StepInput{{Name: "Health", URL: "http://orders.svc:8080/health"}}},
			"http://orders.svc:8080/health"},
	} {
		in := tc.in
		in.Name, in.PrivateLocationIDs = tc.name, on
		m, err := svc.Create(t.Context(), org, in)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if m.URL != tc.url || len(m.PrivateLocationIDs) != 1 || m.PrivateLocationIDs[0] != loc || len(m.Regions) != 0 {
			t.Fatalf("%s: url %q, locations %v, regions %v", tc.name, m.URL, m.PrivateLocationIDs, m.Regions)
		}
	}

	// Metadata and other never-reachable addresses are refused even here.
	for _, url := range []string{"http://169.254.169.254/latest/meta-data/", "http://[fd00:ec2::254]/", "http://100.100.100.200/"} {
		_, err := svc.Create(t.Context(), org, monitors.CreateInput{Name: "m", URL: url, PrivateLocationIDs: on})
		if msg := fieldError(t, err, "url"); !strings.Contains(msg, "never contact") {
			t.Fatalf("%s: %q", url, msg)
		}
	}
}

func TestPublicMonitorsStillRefuseInternalTargets(t *testing.T) {
	svc, _, org := setup(t, "agency", "active")
	for _, in := range []monitors.CreateInput{
		{Name: "m", URL: "http://intranet:8080"},
		{Name: "m", URL: "https://10.0.0.5"},
		{Name: "m", Type: monitors.TypeTCP, URL: "10.0.0.9", TCPPort: ptr(5432)},
		{Name: "m", Type: monitors.TypeDNS, URL: "printer.lan"},
	} {
		_, err := svc.Create(t.Context(), org, in)
		if msg := fieldError(t, err, "url"); !strings.Contains(msg, "private locations") {
			t.Fatalf("%s: %q, want a pointer to private locations", in.URL, msg)
		}
	}
	_, err := svc.Create(t.Context(), org, monitors.CreateInput{Name: "m", Type: monitors.TypeDNS, URL: "example.com", DNSExpected: ptr("10.1.2.3")})
	fieldError(t, err, "dns_expected")
}

func TestARegionOrPrivateLocationsNotBoth(t *testing.T) {
	set, _ := regions.Parse("us,eu")
	pool := testutil.NewPool(t)
	svc := monitors.NewService(pool, plans.NewService("http://app.test"), monitors.WithSecretBox(testutil.SecretBox()), monitors.WithRegions(set))
	var org uuid.UUID
	pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&org)
	pool.Exec(t.Context(), `INSERT INTO subscriptions (organization_id, plan_id, status) SELECT $1, id, 'active' FROM plans WHERE code = 'agency'`, org)
	loc := location(t, pool, org, "Office")
	ctx := t.Context()

	_, err := svc.Create(ctx, org, monitors.CreateInput{Name: "m", URL: "https://example.com", Regions: []string{"eu"}, PrivateLocationIDs: []uuid.UUID{loc}})
	fieldError(t, err, "regions")
	_, err = svc.Create(ctx, org, monitors.CreateInput{Name: "m", Type: monitors.TypeHeartbeat, PrivateLocationIDs: []uuid.UUID{loc}})
	fieldError(t, err, "private_location_ids")

	// Choosing private locations clears the regions; choosing regions clears the locations.
	m, err := svc.Create(ctx, org, monitors.CreateInput{Name: "m", URL: "https://example.com", Regions: []string{"us", "eu"}})
	if err != nil {
		t.Fatal(err)
	}
	m, err = svc.Update(ctx, org, m.ID, monitors.UpdateInput{PrivateLocationIDs: &[]uuid.UUID{loc}})
	if err != nil || len(m.Regions) != 0 || len(m.PrivateLocationIDs) != 1 {
		t.Fatalf("to private: %+v %v", m.Regions, err)
	}
	pool.Exec(ctx, `UPDATE monitors SET locations_offline = true WHERE id = $1`, m.ID)
	m, err = svc.Update(ctx, org, m.ID, monitors.UpdateInput{Regions: &[]string{"eu"}})
	if err != nil || len(m.PrivateLocationIDs) != 0 || len(m.Regions) != 1 || m.LocationsOffline {
		t.Fatalf("back to regions: %+v %+v %v", m.Regions, m.PrivateLocationIDs, err)
	}
}

func TestMovingAPrivateMonitorToRegionsChecksItsTargetAgain(t *testing.T) {
	svc, pool, org := setup(t, "agency", "active")
	loc := location(t, pool, org, "Office")
	m, err := svc.Create(t.Context(), org, monitors.CreateInput{Name: "m", URL: "http://intranet:8080", PrivateLocationIDs: []uuid.UUID{loc}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{PrivateLocationIDs: &[]uuid.UUID{}})
	if msg := fieldError(t, err, "url"); !strings.Contains(msg, "private locations") {
		t.Fatalf("%q", msg)
	}
	// With a public address it moves.
	if _, err := svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{PrivateLocationIDs: &[]uuid.UUID{}, URL: ptr("https://example.com")}); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyUsableLocationsCanBeChosen(t *testing.T) {
	svc, pool, org := setup(t, "agency", "active")
	ctx := t.Context()
	var other uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('other') RETURNING id`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	theirs := location(t, pool, other, "Theirs")
	gone := location(t, pool, org, "Gone")
	pool.Exec(ctx, `UPDATE private_locations SET deleted_at = now() WHERE id = $1`, gone)
	over := location(t, pool, org, "Over")
	pool.Exec(ctx, `UPDATE private_locations SET over_plan = true WHERE id = $1`, over)

	for _, id := range []uuid.UUID{theirs, gone, uuid.New()} {
		_, err := svc.Create(ctx, org, monitors.CreateInput{Name: "m", URL: "http://intranet", PrivateLocationIDs: []uuid.UUID{id}})
		fieldError(t, err, "private_location_ids")
	}
	_, err := svc.Create(ctx, org, monitors.CreateInput{Name: "m", URL: "http://intranet", PrivateLocationIDs: []uuid.UUID{over}})
	if msg := fieldError(t, err, "private_location_ids"); !strings.Contains(msg, "beyond") {
		t.Fatalf("%q", msg)
	}

	// A plan without private locations refuses them with the usual upgrade error.
	fsvc, fpool, free := setup(t, "free", "active")
	floc := location(t, fpool, free, "Old")
	_, err = fsvc.Create(ctx, free, monitors.CreateInput{Name: "m", URL: "http://intranet", PrivateLocationIDs: []uuid.UUID{floc}})
	var le *plans.LimitError
	if !errors.As(err, &le) || le.Kind != plans.LimitPrivateLocs {
		t.Fatalf("free: %v", err)
	}
}

func TestPrivateMonitorStatusesNameTheLocations(t *testing.T) {
	svc, pool, org := setup(t, "agency", "active")
	ctx := t.Context()
	a, b, c := location(t, pool, org, "Office"), location(t, pool, org, "Lab"), location(t, pool, org, "Warehouse")
	pool.Exec(ctx, `UPDATE private_locations SET last_seen_at = now() WHERE id = $1`, a)
	// Warehouse's agent stopped because HawkEye refuses it as too old.
	pool.Exec(ctx, `UPDATE private_locations SET last_seen_at = now() - interval '1 hour', update_needed_since = now() WHERE id = $1`, c)
	m, err := svc.Create(ctx, org, monitors.CreateInput{Name: "m", URL: "http://intranet", PrivateLocationIDs: []uuid.UUID{b, a, c}})
	if err != nil {
		t.Fatal(err)
	}
	pool.Exec(ctx, `INSERT INTO monitor_region_state (monitor_id, region, status) VALUES ($1, $2, 'up')`, m.ID, "pl:"+a.String())
	st, err := svc.RegionStatuses(ctx, org, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Lab's agent never called in (waiting), Office's is online, Warehouse's stopped (offline, needing an update).
	if len(st) != 3 || st[0].Name != "Lab" || !st[0].Waiting || st[0].Offline || st[0].Status != "unknown" || st[1].Name != "Office" ||
		st[1].Offline || st[1].Waiting || st[1].Status != "up" || !st[1].Private || st[2].Name != "Warehouse" || !st[2].Offline || st[2].Waiting ||
		!st[2].UpdateNeeded || st[0].UpdateNeeded || st[1].UpdateNeeded {
		t.Fatalf("%+v", st)
	}
}
