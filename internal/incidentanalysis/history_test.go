package incidentanalysis_test

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"hawkeye/internal/incidentanalysis"
)

func TestHistoryCountsEarlierOutagesAndTheLastCategories(t *testing.T) {
	start := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	ago := func(hours float64, category string) incidentanalysis.PastOutage {
		return incidentanalysis.PastOutage{StartedAt: start.Add(-time.Duration(hours * float64(time.Hour))), Category: category}
	}
	t.Run("a first outage", func(t *testing.T) {
		h := incidentanalysis.HistoryFrom(nil, start)
		raw, _ := json.Marshal(h)
		if string(raw) != `{"outages_last_7_days":0,"outages_last_30_days":0}` {
			t.Fatalf("%s", raw)
		}
	})
	t.Run("repeat outages", func(t *testing.T) {
		past := []incidentanalysis.PastOutage{
			ago(24*20, "network"),           // inside 30 days, outside 7
			ago(30.5, "origin_server"),      // the last one
			ago(24*3, ""),                   // not analyzed
			ago(24*5, "origin_server"),      //
			ago(24*6, "tls_certificate"),    // the fourth newest analysis: not listed
			ago(24*31, "application_error"), // older than 30 days
			ago(-1, "dns"),                  // after this outage started
		}
		h := incidentanalysis.HistoryFrom(past, start)
		if h.Last7Days != 4 || h.Last30Days != 5 || h.LastHoursAgo == nil || *h.LastHoursAgo != 30 {
			t.Fatalf("%+v", h)
		}
		if !slices.Equal(h.LastCategories, []string{"origin_server", "origin_server", "tls_certificate"}) {
			t.Fatalf("categories %v", h.LastCategories)
		}
	})
}
