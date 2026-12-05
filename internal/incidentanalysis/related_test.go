package incidentanalysis_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/incidentanalysis"
	"hawkeye/internal/incidents"
)

func TestRelatedOutagesAreDescribedWithoutAddressesOrNames(t *testing.T) {
	start := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	out := func(name string, minutes int, open bool) incidents.RelatedIncident {
		r := incidents.RelatedIncident{ID: uuid.New(), MonitorID: uuid.New(), MonitorName: name, StartedAt: start.Add(time.Duration(minutes) * time.Minute), Status: "resolved"}
		if open {
			r.Status = "open"
		}
		return r
	}
	groups := []incidents.RelatedGroup{
		{Key: "ip:203.0.113.7", Incidents: []incidents.RelatedIncident{out("Secret Blog", 2, true), out("Secret Shop", -4, false)}},
		{Key: "domain:secret-client.com", Incidents: []incidents.RelatedIncident{out("Secret API", 0, true)}},
		{Key: "net:203.0.113.0/24", Incidents: []incidents.RelatedIncident{out("Secret Docs", 29, true)}},
		{Key: "provider:cloudflare:502", Incidents: []incidents.RelatedIncident{out("A", 1, true)}},
		{Key: "provider:fastly:no-answer", Incidents: []incidents.RelatedIncident{out("B", 1, true)}},
		{Key: "provider:vercel", Incidents: []incidents.RelatedIncident{out("C", 1, true)}},
		{Key: "fail:dns", Incidents: []incidents.RelatedIncident{out("D", 1, true)}},
	}
	got := incidentanalysis.RelatedFrom(groups, start)
	want := []incidentanalysis.RelatedOutages{
		{Shares: "the same server address (hidden)", OtherMonitors: 2, StillOffline: 1, WithinMinutes: 4},
		{Shares: "the same domain (hidden)", OtherMonitors: 1, StillOffline: 1, WithinMinutes: 1},
		{Shares: "neighboring server addresses on the same network (hidden)", OtherMonitors: 1, StillOffline: 1, WithinMinutes: 29},
		{Shares: "Cloudflare, their CDN or host, which answered 502 for each of them", OtherMonitors: 1, StillOffline: 1, WithinMinutes: 1},
		{Shares: "Fastly, their CDN or host, which didn't answer for any of them", OtherMonitors: 1, StillOffline: 1, WithinMinutes: 1},
		{Shares: "Vercel, their CDN or host", OtherMonitors: 1, StillOffline: 1, WithinMinutes: 1},
		{Shares: "the same kind of failure: failed DNS lookups", OtherMonitors: 1, StillOffline: 1, WithinMinutes: 1},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %+v, want %+v", i, got[i], want[i])
		}
	}
	raw, _ := json.Marshal(incidentanalysis.Facts{Related: got})
	for _, secret := range []string{"203.0.113", "secret", "Secret"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("the model would be sent %q: %s", secret, raw)
		}
	}
}
