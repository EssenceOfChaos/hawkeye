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
