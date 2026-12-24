package contact

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// The contact page builds its form from web/src/contactCategories.json, so the form is in the prerendered HTML crawlers read instead of a
// loading message. This test fails when Categories changes and that file is left behind. To refresh it after a deliberate change, run this
// test with UPDATE_CONTACT_JSON=1.
const categoriesJSON = "../../web/src/contactCategories.json"

func TestWebsiteCategoriesMatchTheServer(t *testing.T) {
	want, err := json.MarshalIndent(Categories, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')

	if os.Getenv("UPDATE_CONTACT_JSON") == "1" {
		if err := os.WriteFile(categoriesJSON, want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(categoriesJSON)
	if err != nil {
		t.Fatalf("%v (create it with UPDATE_CONTACT_JSON=1)", err)
	}
	var gotList, wantList []Category
	if err := json.Unmarshal(got, &gotList); err != nil {
		t.Fatalf("web/src/contactCategories.json: %v", err)
	}
	if err := json.Unmarshal(want, &wantList); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotList, wantList) {
		t.Fatalf("web/src/contactCategories.json no longer matches contact.Categories; if the change is deliberate, rerun with UPDATE_CONTACT_JSON=1.\nwant:\n%s", want)
	}
}
