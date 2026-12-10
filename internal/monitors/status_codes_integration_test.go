package monitors_test

import (
	"slices"
	"testing"

	"hawkeye/internal/checks"
	"hawkeye/internal/monitors"
)

// A monitor may accept several status codes and classes; one exact code is also kept in the old single-code field.
func TestExpectedStatusCodes(t *testing.T) {
	svc, pool, org := setup(t, "pro", "active")

	in := newIn("api")
	in.ExpectedStatusCodes = []string{" 401", "2XX", "204", "401"}
	m, err := svc.Create(t.Context(), org, in)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.ExpectedStatusCodes, checks.StatusCodes{"2xx", "401"}) || m.ExpectedStatusCode != nil {
		t.Fatalf("normalized list: %+v %v", m.ExpectedStatusCodes, m.ExpectedStatusCode)
	}
	var single *int
	var stored []string
	if err := pool.QueryRow(t.Context(), `SELECT expected_status_code, expected_status_codes FROM monitors WHERE id = $1`, m.ID).Scan(&single, &stored); err != nil {
		t.Fatal(err)
	}
	if single != nil || !slices.Equal(stored, []string{"2xx", "401"}) {
		t.Fatalf("stored %v %v", single, stored)
	}

	// The single-code field still works, and is written to both columns so workers on the release before read it.
	one := newIn("one")
	one.ExpectedStatusCode = ptr(204)
	m1, err := svc.Create(t.Context(), org, one)
	if err != nil || m1.ExpectedStatusCode == nil || *m1.ExpectedStatusCode != 204 || !slices.Equal(m1.ExpectedStatusCodes, checks.StatusCodes{"204"}) {
		t.Fatalf("single code: %+v %v", m1, err)
	}

	// A row written before the list existed reads as a one-code list.
	if _, err := pool.Exec(t.Context(), `UPDATE monitors SET expected_status_codes = NULL WHERE id = $1`, m1.ID); err != nil {
		t.Fatal(err)
	}
	old, _ := svc.Get(t.Context(), org, m1.ID)
	if !slices.Equal(old.ExpectedStatusCodes, checks.StatusCodes{"204"}) {
		t.Fatalf("old row: %+v", old.ExpectedStatusCodes)
	}

	// Update: a list replaces, an exact single code is mirrored, null clears.
	u, err := svc.Update(t.Context(), org, m1.ID, monitors.UpdateInput{ExpectedStatusCodes: monitors.Nullable[[]string]{Set: true, Value: &[]string{"200", "3xx"}}})
	if err != nil || !slices.Equal(u.ExpectedStatusCodes, checks.StatusCodes{"3xx", "200"}) || u.ExpectedStatusCode != nil {
		t.Fatalf("update to list: %+v %v", u.ExpectedStatusCodes, err)
	}
	name := "renamed"
	u, _ = svc.Update(t.Context(), org, m1.ID, monitors.UpdateInput{Name: &name})
	if !slices.Equal(u.ExpectedStatusCodes, checks.StatusCodes{"3xx", "200"}) {
		t.Fatalf("absent list must be kept: %+v", u.ExpectedStatusCodes)
	}
	// A monitor read back and sent again: a null single code beside a list of several.
	u, err = svc.Update(t.Context(), org, m1.ID, monitors.UpdateInput{ExpectedStatusCode: monitors.Nullable[int]{Set: true},
		ExpectedStatusCodes: monitors.Nullable[[]string]{Set: true, Value: &[]string{"3xx", "200"}}})
	if err != nil || !slices.Equal(u.ExpectedStatusCodes, checks.StatusCodes{"3xx", "200"}) {
		t.Fatalf("round trip: %+v %v", u.ExpectedStatusCodes, err)
	}
	u, _ = svc.Update(t.Context(), org, m1.ID, monitors.UpdateInput{ExpectedStatusCodes: monitors.Nullable[[]string]{Set: true}})
	if len(u.ExpectedStatusCodes) != 0 || u.ExpectedStatusCode != nil {
		t.Fatalf("null must clear: %+v", u)
	}
	u, _ = svc.Update(t.Context(), org, m1.ID, monitors.UpdateInput{ExpectedStatusCode: monitors.Nullable[int]{Set: true, Value: ptr(404)}})
	if !slices.Equal(u.ExpectedStatusCodes, checks.StatusCodes{"404"}) || u.ExpectedStatusCode == nil || *u.ExpectedStatusCode != 404 {
		t.Fatalf("single update: %+v", u)
	}
}

func TestExpectedStatusCodesValidation(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	cases := []struct {
		name  string
		codes []string
		one   *int
		want  string
	}{
		{"out of range", []string{"200", "600"}, nil, "must be a status code from 100 to 599, or a class such as 2xx"},
		{"not a code", []string{"ok"}, nil, "must be a status code from 100 to 599, or a class such as 2xx"},
		{"too many", []string{"200", "201", "202", "203", "204", "205", "206", "207", "208", "226", "300"}, nil, "must be at most 10 codes"},
		{"both, disagreeing", []string{"200"}, ptr(201), "send expected_status_code or expected_status_codes, not both"},
	}
	for _, c := range cases {
		in := newIn("m")
		in.ExpectedStatusCodes, in.ExpectedStatusCode = c.codes, c.one
		_, err := svc.Create(t.Context(), org, in)
		if got := fieldErr(t, err, "expected_status_codes"); got != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
	}

	// Both, agreeing, as a monitor read back and sent again carries them.
	in := newIn("m")
	in.ExpectedStatusCodes, in.ExpectedStatusCode = []string{"200"}, ptr(200)
	_, err := svc.Create(t.Context(), org, in)
	if err != nil {
		t.Fatalf("agreeing fields: %v", err)
	}

	// Heartbeats have no response to check.
	_, err = svc.Create(t.Context(), org, monitors.CreateInput{Type: monitors.TypeHeartbeat, Name: "Job", ExpectedStatusCodes: []string{"200"}})
	fieldErr(t, err, "type")
}

func TestWorkflowStepExpectedStatusCodes(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	m, err := svc.Create(t.Context(), org, monitors.CreateInput{Type: monitors.TypeWorkflow, Name: "Flow",
		Steps: []monitors.StepInput{{Name: "Login", Method: "POST", URL: "https://api.example.com/login", ExpectedStatusCodes: []string{"401", "2xx"}}}})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := svc.Get(t.Context(), org, m.ID)
	if got.Workflow == nil || len(got.Workflow.Steps) != 1 || !slices.Equal(got.Workflow.Steps[0].ExpectedStatusCodes, checks.StatusCodes{"2xx", "401"}) {
		t.Fatalf("step codes: %+v", got.Workflow)
	}

	_, err = svc.Create(t.Context(), org, monitors.CreateInput{Type: monitors.TypeWorkflow, Name: "Flow",
		Steps: []monitors.StepInput{{Name: "Login", Method: "GET", URL: "https://api.example.com/", ExpectedStatusCodes: []string{"9xx"}}}})
	fieldErr(t, err, "steps[0].expected_status_codes")
}
