package incidentanalysis_test

import (
	"encoding/json"
	"testing"
	"time"

	"hawkeye/internal/incidentanalysis"
)

func TestTheDNSChangeIsOneOfTheSameDomainBeforeTheOutage(t *testing.T) {
	start := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	ago := func(m float64) time.Time { return start.Add(-time.Duration(m * float64(time.Minute))) }
	at := func(m float64) *time.Time { v := ago(m); return &v }
	change := func(host, typ string, detectedAgo float64, status string, closedAgo *time.Time) incidentanalysis.ChangeRecord {
		return incidentanalysis.ChangeRecord{Host: host, RecordType: typ, DetectedAt: ago(detectedAgo), Status: status, ClosedAt: closedAgo}
	}
	cases := []struct {
		name    string
		domain  string
		changes []incidentanalysis.ChangeRecord
		want    *incidentanalysis.DNSChange
	}{
		{"none", "shop.co.uk", nil, nil},
		{"an open A change of another host on the same domain", "shop.co.uk", []incidentanalysis.ChangeRecord{change("api.shop.co.uk", "A", 38, "open", nil)},
			&incidentanalysis.DNSChange{RecordType: "A", DetectedMinutes: 38, Status: "open"}},
		{"another domain doesn't count", "shop.co.uk", []incidentanalysis.ChangeRecord{change("other.co.uk", "A", 5, "open", nil)}, nil},
		{"no domain (an address) matches nothing", "", []incidentanalysis.ChangeRecord{change("shop.co.uk", "A", 5, "open", nil)}, nil},
		{"a change detected after the outage started doesn't count", "shop.co.uk", []incidentanalysis.ChangeRecord{change("shop.co.uk", "A", -5, "open", nil)}, nil},
		{"accepted before the outage", "shop.co.uk", []incidentanalysis.ChangeRecord{change("shop.co.uk", "CNAME", 120, "accepted", at(60))},
			&incidentanalysis.DNSChange{RecordType: "CNAME", DetectedMinutes: 120, Status: "accepted"}},
		{"accepted after the outage started was still open then", "shop.co.uk", []incidentanalysis.ChangeRecord{change("shop.co.uk", "A", 20, "accepted", at(-10))},
			&incidentanalysis.DNSChange{RecordType: "A", DetectedMinutes: 20, Status: "open"}},
		{"closed and older than a day doesn't count", "shop.co.uk", []incidentanalysis.ChangeRecord{change("shop.co.uk", "A", 60*25, "reverted", at(60*24))}, nil},
		{"still open after two days still counts", "shop.co.uk", []incidentanalysis.ChangeRecord{change("shop.co.uk", "AAAA", 60*48, "open", nil)},
			&incidentanalysis.DNSChange{RecordType: "AAAA", DetectedMinutes: 60 * 48, Status: "open"}},
		{"an address record wins over a newer MX change", "shop.co.uk",
			[]incidentanalysis.ChangeRecord{change("shop.co.uk", "MX", 5, "open", nil), change("www.shop.co.uk", "A", 90, "accepted", at(80))},
			&incidentanalysis.DNSChange{RecordType: "A", DetectedMinutes: 90, Status: "accepted"}},
		{"of two address records the newer wins", "shop.co.uk",
			[]incidentanalysis.ChangeRecord{change("shop.co.uk", "A", 300, "open", nil), change("www.shop.co.uk", "CNAME", 30, "reverted", at(10))},
			&incidentanalysis.DNSChange{RecordType: "CNAME", DetectedMinutes: 30, Status: "reverted"}},
		{"an MX change alone is still sent", "shop.co.uk", []incidentanalysis.ChangeRecord{change("shop.co.uk", "MX", 5, "open", nil)},
			&incidentanalysis.DNSChange{RecordType: "MX", DetectedMinutes: 5, Status: "open"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := incidentanalysis.DNSChangeFrom(c.changes, c.domain, start)
			if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestTheDNSChangeIsSentWithoutItsHostOrValues(t *testing.T) {
	raw, _ := json.Marshal(incidentanalysis.Facts{DNSChange: &incidentanalysis.DNSChange{RecordType: "A", DetectedMinutes: 38, Status: "open"}})
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	d, _ := json.Marshal(got["dns_change"])
	if string(d) != `{"detected_minutes_before_outage":38,"record_type":"A","status":"open"}` {
		t.Fatalf("dns_change %s", d)
	}
}
