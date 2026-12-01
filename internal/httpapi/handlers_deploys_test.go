package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"

	"hawkeye/internal/deploys"
)

// The message names the TCP monitors a check leaves to their schedule, so "0 checked" never reads as if nothing was covered.
func TestDeployOutcomeMessageCountsScheduledOnly(t *testing.T) {
	failure := "Connection refused"
	tcp := deploys.ScheduledOnly{Name: "Database"}
	cases := []struct {
		name string
		out  deploys.Outcome
		want string
	}{
		{"no TCP monitors", deploys.Outcome{Passed: true, Checks: []deploys.Check{{Name: "Site", Passed: true}}},
			"Every monitor passed its check (1 checked)."},
		{"one TCP monitor", deploys.Outcome{Passed: true, ScheduledOnly: []deploys.ScheduledOnly{tcp}},
			"Every monitor passed its check (0 checked). 1 monitor left to its schedule."},
		{"two TCP monitors", deploys.Outcome{Passed: true, Checks: []deploys.Check{{Name: "Site", Passed: true}}, ScheduledOnly: []deploys.ScheduledOnly{tcp, tcp}},
			"Every monitor passed its check (1 checked). 2 monitors left to their schedule."},
		{"a failure", deploys.Outcome{Checks: []deploys.Check{{Name: "Site", Error: &failure}}, ScheduledOnly: []deploys.ScheduledOnly{tcp}},
			"1 of 1 monitors failed their check: Site (Connection refused). 1 monitor left to its schedule."},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		if err := deployOutcome(echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/", nil), rec), nil, tc.out, true); err != nil {
			t.Fatal(err)
		}
		var body struct {
			Message string `json:"message"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Message != tc.want {
			t.Errorf("%s: message %q, want %q", tc.name, body.Message, tc.want)
		}
	}
}
