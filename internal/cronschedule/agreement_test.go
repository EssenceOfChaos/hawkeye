package cronschedule

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"
)

// The free cron expression explainer (web/src/tools/cron.ts) reads cron in the browser, so it can explain an expression as it is typed. It must
// agree with this package, which decides when heartbeats are due: testdata/agreement.json lists expressions with what this package makes of them,
// and the web test (web/src/tools/cron.test.ts) checks the explainer gets the same. Set UPDATE_CRON_AGREEMENT=1 to rewrite the answers after
// adding a case.

const agreementFile = "testdata/agreement.json"

type agreementCase struct {
	Expr    string   `json:"expr"`
	TZ      string   `json:"tz,omitempty"`
	From    string   `json:"from"`
	Invalid bool     `json:"invalid,omitempty"`
	Next    []string `json:"next,omitempty"`
}

// answer is what this package makes of an expression: invalid (Parse or Check refuses it), or its next five runs, in UTC.
func answer(c agreementCase) (agreementCase, error) {
	out := agreementCase{Expr: c.Expr, TZ: c.TZ, From: c.From}
	from, err := time.Parse(time.RFC3339, c.From)
	if err != nil {
		return out, err
	}
	s, err := Parse(c.Expr, c.TZ)
	if err == nil {
		_, err = s.Check(from)
	}
	if err != nil {
		out.Invalid = true
		return out, nil
	}
	for _, t := range s.NextRuns(from, 5) {
		out.Next = append(out.Next, t.UTC().Format(time.RFC3339))
	}
	return out, nil
}

func TestTheExplainerAgreementFileMatchesThisPackage(t *testing.T) {
	raw, err := os.ReadFile(agreementFile)
	if err != nil {
		t.Fatal(err)
	}
	var cases []agreementCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 30 {
		t.Fatalf("only %d cases", len(cases))
	}
	got := make([]agreementCase, len(cases))
	for i, c := range cases {
		if got[i], err = answer(c); err != nil {
			t.Fatalf("%q: %v", c.Expr, err)
		}
	}
	if os.Getenv("UPDATE_CRON_AGREEMENT") == "1" {
		b, err := json.MarshalIndent(got, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(agreementFile, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	for i := range cases {
		if !reflect.DeepEqual(cases[i], got[i]) {
			t.Errorf("%q in %q from %s: the file says %+v, this package says %+v (UPDATE_CRON_AGREEMENT=1 rewrites it)", cases[i].Expr, cases[i].TZ, cases[i].From, cases[i], got[i])
		}
	}
}
