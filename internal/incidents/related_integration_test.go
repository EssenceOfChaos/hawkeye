package incidents_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/incidents"
)

// keyedOutage adds an open incident of a new monitor of org, started at `at`, with cause keys.
func (e *env) keyedOutage(t *testing.T, org uuid.UUID, name string, at time.Time, keys ...string) uuid.UUID {
	t.Helper()
	var mon, inc uuid.UUID
	if err := e.pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds) VALUES ($1, $2, 'https://example.com', 60)
		RETURNING id`, org, name).Scan(&mon); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(t.Context(), `INSERT INTO incidents (monitor_id, started_at) VALUES ($1, $2) RETURNING id`, mon, at).Scan(&inc); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO incident_cause_keys (incident_id, organization_id, started_at, key) SELECT $1, $2, $3, unnest($4::text[])`,
		inc, org, at, keys); err != nil {
		t.Fatal(err)
	}
	return inc
}

func TestRelatedOutagesAreGroupedByWhatTheyShare(t *testing.T) {
	e := newEnv(t, 4)
	now := time.Now().UTC().Truncate(time.Second)
	server := []string{"domain:example.com", "ip:203.0.113.7", "net:203.0.113.0/24"}
	shop := e.keyedOutage(t, e.org, "Shop", now, server...)
	e.keyedOutage(t, e.org, "Blog", now.Add(2*time.Minute), server...)
	e.keyedOutage(t, e.org, "API", now.Add(-5*time.Minute), "domain:example.com", "ip:198.51.100.2", "net:198.51.100.0/24")
	e.keyedOutage(t, e.org, "Docs", now.Add(29*time.Minute), "fail:timeout", "net:203.0.113.0/24")
	// Not related: an hour later on the same server, another organization's outage on the same server, and a deleted monitor's.
	e.keyedOutage(t, e.org, "Later", now.Add(time.Hour), server...)
	var other uuid.UUID
	if err := e.pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('other') RETURNING id`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	e.keyedOutage(t, other, "Someone else's", now, server...)
	gone := e.keyedOutage(t, e.org, "Deleted", now, server...)
	if _, err := e.pool.Exec(t.Context(), `UPDATE monitors SET deleted_at = now() WHERE id = (SELECT monitor_id FROM incidents WHERE id = $1)`, gone); err != nil {
		t.Fatal(err)
	}

	groups, err := incidents.Related(t.Context(), e.pool, e.org, shop)
	if err != nil {
		t.Fatal(err)
	}
	type g struct{ key, shared, names string }
	var got []g
	for _, x := range groups {
		names := ""
		for _, i := range x.Incidents {
			names += i.MonitorName + ";"
		}
		got = append(got, g{x.Key, x.Shared, names})
	}
	want := []g{
		{"ip:203.0.113.7", "On the same server (203.0.113.7)", "Blog;"},
		{"domain:example.com", "On example.com", "API;"},
		{"net:203.0.113.0/24", "On the same network (203.0.113.0/24)", "Docs;"},
	}
	if len(got) != len(want) {
		t.Fatalf("groups %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("group %d: %+v, want %+v", i, got[i], want[i])
		}
	}

	// The incident list counts the same outages.
	list, _, err := incidents.List(t.Context(), e.pool, e.org, incidents.Filter{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range list {
		if in.ID == shop && in.RelatedCount != 3 {
			t.Fatalf("Shop's related count is %d, want 3", in.RelatedCount)
		}
		if in.MonitorName == "Later" && in.RelatedCount != 0 {
			t.Fatalf("an outage an hour later counts %d related", in.RelatedCount)
		}
	}
}

func TestRelatedOutagesAreCapped(t *testing.T) {
	e := newEnv(t, 4)
	now := time.Now().UTC().Truncate(time.Second)
	first := e.keyedOutage(t, e.org, "First", now, "ip:203.0.113.7")
	for i := range incidents.MaxRelated + 5 {
		e.keyedOutage(t, e.org, "Site", now.Add(time.Duration(i)*time.Second), "ip:203.0.113.7")
	}
	groups, err := incidents.Related(t.Context(), e.pool, e.org, first)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || len(groups[0].Incidents) != incidents.MaxRelated {
		t.Fatalf("%d groups, %d outages", len(groups), len(groups[0].Incidents))
	}
}
