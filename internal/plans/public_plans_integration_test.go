package plans_test

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"hawkeye/internal/plans"
	"hawkeye/internal/testutil"
)

// The website states plan prices and limits where it can't load them from the API: the comparison pages and structured data, which are
// rendered into the HTML at build time. They read web/src/plans.json, and this test fails when the migrations change a plan and that file is
// left behind. To refresh it after a deliberate change, run this test with UPDATE_PLANS_JSON=1.
const plansJSON = "../../web/src/plans.json"

func TestWebsitePlansMatchTheDatabase(t *testing.T) {
	pool := testutil.NewPool(t)
	list, err := plans.List(t.Context(), pool)
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')

	if os.Getenv("UPDATE_PLANS_JSON") == "1" {
		if err := os.WriteFile(plansJSON, want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(plansJSON)
	if err != nil {
		t.Fatalf("%v (create it with UPDATE_PLANS_JSON=1)", err)
	}
	var gotPlans, wantPlans any
	if err := json.Unmarshal(got, &gotPlans); err != nil {
		t.Fatalf("web/src/plans.json: %v", err)
	}
	if err := json.Unmarshal(want, &wantPlans); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotPlans, wantPlans) {
		t.Fatalf("web/src/plans.json no longer matches the plans table; if the change is deliberate, rerun with UPDATE_PLANS_JSON=1 and check the pages that quote it.\nwant:\n%s", want)
	}
}
