package uptimerobot

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"hawkeye/internal/imports"
)

// TestMapTheStepZeroAccount reads every Step 0 fixture through the client, as the import will, and maps the account on the Free plan.
func TestMapTheStepZeroAccount(t *testing.T) {
	var all []json.RawMessage
	for _, f := range []string{"monitors.json", "monitors_basic_auth.json", "monitors_bearer_auth.json", "monitors_keyword.json",
		"monitors_ping.json", "monitors_port.json"} {
		var page struct{ Data []json.RawMessage }
		if err := json.Unmarshal([]byte(fixture(t, f)), &page); err != nil {
			t.Fatal(err)
		}
		all = append(all, page.Data...)
	}
	body, _ := json.Marshal(map[string]any{"data": all, "nextLink": nil})
	srv := accountServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/monitors": func(w http.ResponseWriter, _ *http.Request) { respond(w, 200, string(body)) },
	})
	c, _ := testClient(t, srv)
	a, err := c.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	p, secrets := Map(a, Target{Plan: freePlan})

	count := map[string]int{}
	for _, it := range p.Items {
		count[string(it.Kind)+"/"+string(it.Outcome)]++
		for _, ch := range it.Changes {
			if ch.Reason != "" && !ch.Reason.Valid() {
				t.Errorf("%s: unknown reason %q", it.Ref, ch.Reason)
			}
		}
	}
	want := map[string]int{
		"monitor/as_is":     10, // 7 websites, basic auth, bearer auth, keyword
		"monitor/ask":       2,  // ping, port 80
		"destination/as_is": 1,  // the email contact; SMS and voice were never activated
		"status_page/as_is": 1,
	}
	if len(count) != len(want) {
		t.Errorf("items: %v", count)
	}
	for k, n := range want {
		if count[k] != n {
			t.Errorf("%s: %d, want %d (all: %v)", k, count[k], n, count)
		}
	}

	byReason := map[imports.Reason]int{}
	for _, q := range p.Questions {
		if !q.Reason.Valid() {
			t.Errorf("question %s: unknown reason %q", q.ID, q.Reason)
		}
		byReason[q.Reason] += len(q.About)
	}
	if len(byReason) != 2 || byReason[imports.ReasonPing] != 1 || byReason[imports.ReasonPortNotSupported] != 1 {
		t.Errorf("questions: %v", byReason)
	}
	for _, n := range p.Notes {
		if n.Reason != "" && !n.Reason.Valid() {
			t.Errorf("note: unknown reason %q", n.Reason)
		}
	}

	// Every monitor links the email destination, the one contact that moves.
	for _, it := range p.Items {
		if it.Monitor != nil && (len(it.Monitor.Destinations) != 1 || it.Monitor.Destinations[0] != "ur:contact:1001") {
			t.Errorf("%s: destinations %v", it.Ref, it.Monitor.Destinations)
		}
	}

	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var found int
	for _, m := range a.Monitors {
		if m.HTTPPassword == "" {
			continue
		}
		found++
		if strings.Contains(string(raw), m.HTTPPassword) {
			t.Errorf("monitor %d: its password or token is in the preview", m.ID)
		}
		if secrets[ref("monitor", m.ID)] != m.HTTPPassword {
			t.Errorf("monitor %d: its secret wasn't kept", m.ID)
		}
	}
	if found != 2 {
		t.Errorf("the fixtures have a password and a token; found %d", found)
	}
}
