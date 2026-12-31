package httpapi_test

import "testing"

// Adding the first monitor records the milestone at once; the card is offered once, and the person can turn the cards off.
func TestTheFirstMonitorCardIsOfferedOnce(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "owner@example.org")
	if r := c.call("GET", "/api/v1/milestones/next", nil); r.Status != 200 || r.Body["milestone"] != nil {
		t.Fatalf("before any monitor: %d %v", r.Status, r.Body)
	}
	if r := c.call("POST", "/api/v1/monitors", map[string]any{"name": "Shop", "url": "https://shop.example.com"}); r.Status != 201 {
		t.Fatalf("create: %d %v", r.Status, r.Body)
	}
	if r := c.call("GET", "/api/v1/milestones/next", nil); r.Status != 200 || r.Body["milestone"] != nil {
		t.Fatalf("before the address is verified: %d %v", r.Status, r.Body)
	}
	e.verify(t, c, "owner@example.org")
	r := c.call("GET", "/api/v1/milestones/next", nil)
	m, _ := r.Body["milestone"].(map[string]any)
	if m == nil || m["kind"] != "first_monitor" {
		t.Fatalf("after the first monitor: %d %v", r.Status, r.Body)
	}
	id := m["id"].(string)
	if r := c.call("POST", "/api/v1/milestones/"+id+"/view", map[string]any{}); r.Status != 204 {
		t.Fatalf("shown: %d %v", r.Status, r.Body)
	}
	if r := c.call("POST", "/api/v1/milestones/"+id+"/view", map[string]any{"action": "shared_telegram"}); r.Status != 204 {
		t.Fatalf("shared: %d %v", r.Status, r.Body)
	}
	if r := c.call("POST", "/api/v1/milestones/"+id+"/view", map[string]any{"action": "tweeted"}); r.Status != 400 {
		t.Fatalf("unknown action: %d", r.Status)
	}
	if r := c.call("POST", "/api/v1/milestones/not-an-id/view", map[string]any{}); r.Status != 404 {
		t.Fatalf("bad id: %d", r.Status)
	}
	if r := c.call("POST", "/api/v1/monitors", map[string]any{"name": "Blog", "url": "https://blog.example.com"}); r.Status != 201 {
		t.Fatalf("second monitor: %d", r.Status)
	}
	if r := c.call("GET", "/api/v1/milestones/next", nil); r.Body["milestone"] != nil {
		t.Fatalf("offered again: %v", r.Body)
	}

	// The person's data export lists the card and what they did with it.
	cards, _ := c.call("GET", "/api/v1/account/export", nil).Body["milestone_cards"].([]any)
	if len(cards) != 1 || cards[0].(map[string]any)["kind"] != "first_monitor" || cards[0].(map[string]any)["action"] != "shared_telegram" {
		t.Fatalf("export: %v", cards)
	}

	// Someone else can't record views of this organization's milestone.
	other, _ := e.register(t, "other@example.org")
	if r := other.call("POST", "/api/v1/milestones/"+id+"/view", map[string]any{}); r.Status != 404 {
		t.Fatalf("another organization: %d", r.Status)
	}
	if r := e.newClient(t).call("GET", "/api/v1/milestones/next", nil); r.Status != 401 {
		t.Fatalf("signed out: %d", r.Status)
	}

	if r := c.call("GET", "/api/v1/account/share-prompts", nil); r.Status != 200 || r.Body["share_prompts"] != true {
		t.Fatalf("on by default: %d %v", r.Status, r.Body)
	}
	if r := c.call("PUT", "/api/v1/account/share-prompts", map[string]any{"share_prompts": false}); r.Status != 200 || r.Body["share_prompts"] != false {
		t.Fatalf("off: %d %v", r.Status, r.Body)
	}
	if r := c.call("GET", "/api/v1/account/share-prompts", nil); r.Body["share_prompts"] != false {
		t.Fatalf("stays off: %v", r.Body)
	}
	if r := c.call("PUT", "/api/v1/account/share-prompts", map[string]any{}); r.Status != 400 {
		t.Fatalf("missing field: %d", r.Status)
	}
}
