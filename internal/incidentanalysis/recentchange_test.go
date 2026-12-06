package incidentanalysis_test

import (
	"encoding/json"
	"testing"
	"time"

	"hawkeye/internal/incidentanalysis"
)

func TestTheRecentChangeIsTheWindowThatEndedLastWithinTheHour(t *testing.T) {
	start := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	ago := func(m float64) time.Time { return start.Add(-time.Duration(m * float64(time.Minute))) }
	at := func(m float64) *time.Time { v := ago(m); return &v }
	deploy := func(startedAgo float64, minutes int, finishedAgo *time.Time) incidentanalysis.Window {
		return incidentanalysis.Window{Kind: "deploy", StartsAt: ago(startedAgo), Duration: time.Duration(minutes) * time.Minute, Repeat: "none", EndedAt: finishedAgo}
	}
	scheduled := func(startsAt time.Time, minutes int, repeat string) incidentanalysis.Window {
		return incidentanalysis.Window{Kind: "scheduled", StartsAt: startsAt, Duration: time.Duration(minutes) * time.Minute, Repeat: repeat}
	}
	cases := []struct {
		name    string
		windows []incidentanalysis.Window
		want    *incidentanalysis.RecentChange
	}{
		{"none", nil, nil},
		{"a deploy the pipeline finished 4 minutes before", []incidentanalysis.Window{deploy(10, 30, at(4))},
			&incidentanalysis.RecentChange{Kind: "deploy", EndedMinutes: 4, HowItEnded: "finished"}},
		{"a deploy that ran out its minutes", []incidentanalysis.Window{deploy(25, 15, nil)},
			&incidentanalysis.RecentChange{Kind: "deploy", EndedMinutes: 10, HowItEnded: "timed_out"}},
		{"a deploy finished after its minutes had already run out counts as timed out", []incidentanalysis.Window{deploy(25, 15, at(2))},
			&incidentanalysis.RecentChange{Kind: "deploy", EndedMinutes: 10, HowItEnded: "timed_out"}},
		{"a deploy that ended more than an hour before", []incidentanalysis.Window{deploy(90, 15, at(61))}, nil},
		{"a deploy still running when the outage started", []incidentanalysis.Window{deploy(5, 15, nil)}, nil},
		{"a deploy that ended within the clock's slack", []incidentanalysis.Window{deploy(10, 30, at(-0.5))},
			&incidentanalysis.RecentChange{Kind: "deploy", EndedMinutes: 0, HowItEnded: "finished"}},
		{"a one-off maintenance window", []incidentanalysis.Window{scheduled(ago(80), 60, "none")},
			&incidentanalysis.RecentChange{Kind: "maintenance", EndedMinutes: 20, HowItEnded: "as_scheduled"}},
		{"a nightly window from months ago whose last occurrence ended 30 minutes before",
			[]incidentanalysis.Window{scheduled(ago(90).AddDate(0, -3, 0), 60, "daily")},
			&incidentanalysis.RecentChange{Kind: "maintenance", EndedMinutes: 30, HowItEnded: "as_scheduled"}},
		{"a weekly window whose last occurrence ended days ago", []incidentanalysis.Window{scheduled(ago(60*24*3), 60, "weekly")}, nil},
		{"the most recent of several wins", []incidentanalysis.Window{deploy(50, 30, at(40)), scheduled(ago(70), 60, "none"), deploy(20, 30, at(12))},
			&incidentanalysis.RecentChange{Kind: "maintenance", EndedMinutes: 10, HowItEnded: "as_scheduled"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := incidentanalysis.RecentChangeFrom(c.windows, start)
			if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestTheRecentChangeIsSentWithoutItsNameOrNote(t *testing.T) {
	raw, _ := json.Marshal(incidentanalysis.Facts{RecentChange: &incidentanalysis.RecentChange{Kind: "deploy", EndedMinutes: 4, HowItEnded: "finished"}})
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	rc, _ := json.Marshal(got["recent_change"])
	if string(rc) != `{"ended_minutes_before_outage":4,"how_it_ended":"finished","kind":"deploy"}` {
		t.Fatalf("recent_change %s", rc)
	}
}
