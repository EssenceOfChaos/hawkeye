package monitors_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"

	"hawkeye/internal/monitors"
)

// A full Enterprise account changes all of its 1,000 monitors in one go.
func TestBulkChangesAThousandMonitors(t *testing.T) {
	svc, pool, org := setup(t, "enterprise", "active")
	rows, err := pool.Query(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds)
		SELECT $1, 'Site ' || g, 'https://site-' || g || '.example.com', 300 FROM generate_series(1, 1000) g RETURNING id`, org)
	if err != nil {
		t.Fatal(err)
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	tag, err := svc.CreateTag(t.Context(), org, monitors.TagInput{Name: "Everything"})
	if err != nil {
		t.Fatal(err)
	}
	minute := 60
	for _, in := range []monitors.BulkInput{
		{Action: monitors.BulkAddTags, TagIDs: []uuid.UUID{tag.ID}},
		{Action: monitors.BulkPause},
		{Action: monitors.BulkResume},
		{Action: monitors.BulkSetInterval, CheckIntervalSeconds: &minute},
		{Action: monitors.BulkDelete},
	} {
		in.MonitorIDs = ids
		if n, err := svc.Bulk(t.Context(), org, in); err != nil || n != 1000 {
			t.Fatalf("%s: %d monitors, %v", in.Action, n, err)
		}
	}
	var left int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM monitors WHERE organization_id = $1 AND deleted_at IS NULL`, org).Scan(&left); err != nil || left != 0 {
		t.Fatalf("%d monitors left (%v)", left, err)
	}
}

// One monitor runs from every private location the plan includes: 15 on Enterprise, 5 on Agency.
func TestAMonitorRunsFromEveryPrivateLocationOfItsPlan(t *testing.T) {
	for plan, most := range map[string]int{"enterprise": 15, "agency": 5} {
		t.Run(plan, func(t *testing.T) {
			svc, pool, org := setup(t, plan, "active")
			ids := make([]uuid.UUID, most+1)
			for i := range ids {
				if err := pool.QueryRow(t.Context(), `INSERT INTO private_locations (organization_id, name) VALUES ($1, $2) RETURNING id`,
					org, fmt.Sprintf("Office %d", i)).Scan(&ids[i]); err != nil {
					t.Fatal(err)
				}
			}
			in := newIn("Intranet")
			in.PrivateLocationIDs = ids[:most]
			m, err := svc.Create(t.Context(), org, in)
			if err != nil || len(m.PrivateLocationIDs) != most {
				t.Fatalf("%d locations: %v", most, err)
			}
			in.Name, in.PrivateLocationIDs = "Too many", ids
			if _, err := svc.Create(t.Context(), org, in); err == nil {
				t.Fatalf("%d locations were accepted", most+1)
			}
		})
	}
}
