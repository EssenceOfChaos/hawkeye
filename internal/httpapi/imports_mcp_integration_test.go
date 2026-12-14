package httpapi_test

import (
	"strings"
	"testing"
)

// importForMCP makes a preview through the page's endpoint (the only way a key is entered) and returns the owner, the import and a key.
func importForMCP(t *testing.T, e *env, scope string) (*client, string, string, map[string]any) {
	t.Helper()
	owner, _ := e.importOwner(t, "owner@example.com")
	r := owner.call("POST", "/api/v1/imports/uptimerobot", map[string]string{"key": readOnlyKey})
	if r.Status != 201 {
		t.Fatalf("preview: %d %v", r.Status, r.Body)
	}
	_, token := newKey(t, owner, map[string]any{"name": "Claude", "scope": scope})
	return owner, r.Body["id"].(string), token, r.Body
}

func TestMCPStartImportLinksToThePage(t *testing.T) {
	e := newImportEnv(t, nil)
	owner, _ := e.importOwner(t, "owner@example.com")
	_, token := newKey(t, owner, map[string]any{"name": "Claude", "scope": "read"})
	s := e.mcpSession(t, token)
	out := mustOK(t, callTool(t, s, "start_import", map[string]any{"source": "uptimerobot"}), "start_import")
	if url, _ := out["url"].(string); !strings.HasSuffix(url, "/monitors/import/uptimerobot") {
		t.Errorf("url: %v", out["url"])
	}
	if say, _ := out["say"].(string); !strings.Contains(say, "read-only") || !strings.Contains(say, "Don't paste the key here") {
		t.Errorf("say: %v", out["say"])
	}
	if r := callTool(t, s, "start_import", map[string]any{"source": "pingdom"}); !r.IsError || !strings.Contains(r.Text, "uptimerobot") {
		t.Errorf("another source: %+v", r)
	}
}

func TestMCPImportPreviewWithoutCredentials(t *testing.T) {
	e := newImportEnv(t, nil)
	owner, _ := e.importOwner(t, "owner@example.com")
	_, token := newKey(t, owner, map[string]any{"name": "Claude", "scope": "read"})
	s := e.mcpSession(t, token)
	if r := callTool(t, s, "get_import_preview", nil); !r.IsError || !strings.Contains(r.Text, "start_import") {
		t.Fatalf("no preview yet: %+v", r)
	}
	r := owner.call("POST", "/api/v1/imports/uptimerobot", map[string]string{"key": readOnlyKey})
	if r.Status != 201 {
		t.Fatalf("preview: %d %v", r.Status, r.Body)
	}
	id := r.Body["id"].(string)
	got := callTool(t, s, "get_import_preview", nil)
	out := mustOK(t, got, "get_import_preview")
	if out["import_id"] != id || !strings.HasSuffix(out["page_url"].(string), "?import="+id) {
		t.Errorf("preview: %v %v", out["import_id"], out["page_url"])
	}
	qs, _ := out["questions"].([]any)
	if len(qs) == 0 || len(qs[0].(map[string]any)["options"].([]any)) < 2 {
		t.Errorf("questions: %v", out["questions"])
	}
	if strings.Contains(got.Text, fixturePass) || strings.Contains(got.Text, readOnlyKey) {
		t.Error("a credential reached Claude")
	}
}

func TestMCPApplyImportNeedsEveryAnswer(t *testing.T) {
	e := newImportEnv(t, nil)
	_, id, token, stored := importForMCP(t, e, "write")
	answers := moveAnswers(t, stored)
	var dropped string
	for q := range answers {
		dropped = q
		delete(answers, q)
		break
	}
	if dropped == "" {
		t.Fatal("the fixture account has no questions")
	}
	r := callTool(t, e.mcpSession(t, token), "apply_import", map[string]any{"import_id": id, "answers": answers})
	if !r.IsError || !strings.Contains(r.Text, dropped) {
		t.Fatalf("missing answer: %+v", r)
	}
	var n int
	if err := e.pool.QueryRow(t.Context(), `SELECT count(*) FROM monitors`).Scan(&n); err != nil || n != 0 {
		t.Errorf("monitors made: %d %v", n, err)
	}
}

func TestMCPApplyImport(t *testing.T) {
	e := newImportEnv(t, nil)
	_, id, token, stored := importForMCP(t, e, "write")
	s := e.mcpSession(t, token)
	r := callTool(t, s, "apply_import", map[string]any{"import_id": id, "answers": moveAnswers(t, stored)})
	out := mustOK(t, r, "apply_import")
	if created, _ := out["created"].([]any); len(created) == 0 {
		t.Errorf("nothing created: %v", out)
	}
	if strings.Contains(r.Text, "webhook_secrets") || strings.Contains(r.Text, fixturePass) {
		t.Errorf("a secret reached Claude: %s", r.Text)
	}
	var n int
	if err := e.pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_events WHERE action = 'import.applied' AND details->>'via' = 'mcp'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("security log entries: %d %v", n, err)
	}
	if again := callTool(t, s, "apply_import", map[string]any{"import_id": id, "answers": moveAnswers(t, stored)}); !again.IsError || !strings.Contains(again.Text, "already applied") {
		t.Errorf("second apply: %+v", again)
	}
	read := mustOK(t, callTool(t, s, "get_import_preview", map[string]any{"import_id": id}), "get_import_preview")
	if read["applied"] != true || read["result"] == nil {
		t.Errorf("applied preview: %v", read)
	}
}

func TestMCPApplyImportRefusals(t *testing.T) {
	e := newImportEnv(t, nil)
	owner, id, readToken, stored := importForMCP(t, e, "read")
	r := callTool(t, e.mcpSession(t, readToken), "apply_import", map[string]any{"import_id": id, "answers": moveAnswers(t, stored)})
	if !r.IsError || !strings.Contains(r.Text, "read-only") {
		t.Errorf("read-only key: %+v", r)
	}
	_, writeToken := newKey(t, owner, map[string]any{"name": "Claude write", "scope": "write"})
	if _, err := e.pool.Exec(t.Context(), `UPDATE users SET email_verified_at = NULL`); err != nil {
		t.Fatal(err)
	}
	r = callTool(t, e.mcpSession(t, writeToken), "apply_import", map[string]any{"import_id": id, "answers": moveAnswers(t, stored)})
	if !r.IsError || !strings.Contains(r.Text, "Verify your email address") {
		t.Errorf("unverified: %+v", r)
	}
	var applied bool
	if err := e.pool.QueryRow(t.Context(), `SELECT applied_at IS NOT NULL FROM imports WHERE id = $1`, id).Scan(&applied); err != nil || applied {
		t.Errorf("the import was claimed: %v %v", applied, err)
	}
}

func TestMCPApplyImportRefusesWhatItCantFind(t *testing.T) {
	e := newImportEnv(t, nil)
	_, id, token, stored := importForMCP(t, e, "write")
	s := e.mcpSession(t, token)
	answers := moveAnswers(t, stored)
	if r := callTool(t, s, "apply_import", map[string]any{"import_id": id, "answers": answers, "leave": []string{"Example 1"}}); !r.IsError || !strings.Contains(r.Text, "leave.Example 1") {
		t.Errorf("a name in leave: %+v", r)
	}
	var applied bool
	if err := e.pool.QueryRow(t.Context(), `SELECT applied_at IS NOT NULL FROM imports WHERE id = $1`, id).Scan(&applied); err != nil || applied {
		t.Fatalf("the import was claimed: %v %v", applied, err)
	}
	if r := callTool(t, s, "apply_import", map[string]any{"import_id": "00000000-0000-0000-0000-000000000001", "answers": answers}); !r.IsError || !strings.Contains(r.Text, "wasn't found") {
		t.Errorf("an unknown import: %+v", r)
	}
	if _, err := e.pool.Exec(t.Context(), `UPDATE imports SET expires_at = now() - interval '1 minute' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if r := callTool(t, s, "apply_import", map[string]any{"import_id": id, "answers": answers}); !r.IsError || !strings.Contains(r.Text, "expired") {
		t.Errorf("an expired import: %+v", r)
	}
}

func TestMCPMemberApplyListsOwnerOnlyItemsAsFailed(t *testing.T) {
	e := newImportEnv(t, nil)
	_, org := e.importOwner(t, "owner@example.com")
	member, _ := e.register(t, "member@example.com")
	e.markVerified(t, "member@example.com")
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO organization_members (organization_id, user_id, role) SELECT $1, id, 'member' FROM users WHERE email = 'member@example.com'`, org); err != nil {
		t.Fatal(err)
	}
	r := member.callIn(org, "POST", "/api/v1/imports/uptimerobot", map[string]string{"key": readOnlyKey})
	if r.Status != 201 {
		t.Fatalf("preview: %d %v", r.Status, r.Body)
	}
	k := member.callIn(org, "POST", "/api/v1/api-keys", map[string]any{"name": "Member Claude", "scope": "write"})
	if k.Status != 201 {
		t.Fatalf("key: %d %v", k.Status, k.Body)
	}
	out := mustOK(t, callTool(t, e.mcpSession(t, k.Body["token"].(string)), "apply_import",
		map[string]any{"import_id": r.Body["id"].(string), "answers": moveAnswers(t, r.Body)}), "apply_import")
	kinds := map[string]bool{}
	for _, f := range out["failed"].([]any) {
		item := f.(map[string]any)
		if strings.Contains(item["text"].(string), "owner") {
			kinds[item["kind"].(string)] = true
		}
	}
	for _, k := range []string{"destination", "status_page"} { // the stand-in account has no maintenance windows
		if !kinds[k] {
			t.Errorf("no %s listed as needing the owner: %v", k, out["failed"])
		}
	}
	for _, c := range out["created"].([]any) {
		if kind := c.(map[string]any)["kind"]; kind != "monitor" {
			t.Errorf("a member created a %v", kind)
		}
	}
}
