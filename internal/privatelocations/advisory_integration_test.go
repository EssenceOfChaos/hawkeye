package privatelocations_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/email"
	"hawkeye/internal/privatelocations"
	"hawkeye/internal/validation"
)

func (e *env) member(t *testing.T, org uuid.UUID, role string) string {
	t.Helper()
	addr := uuid.NewString() + "@example.com"
	if _, err := e.pool.Exec(t.Context(), `WITH u AS (INSERT INTO users (email, password_hash) VALUES ($2, 'x') RETURNING id)
		INSERT INTO organization_members (organization_id, user_id, role) SELECT $1, id, $3 FROM u`, org, addr, role); err != nil {
		t.Fatal(err)
	}
	return addr
}

func (e *env) reports(t *testing.T, loc uuid.UUID, version string) {
	t.Helper()
	if _, err := e.pool.Exec(t.Context(), `UPDATE private_locations SET agent_version = $2 WHERE id = $1`, loc, version); err != nil {
		t.Fatal(err)
	}
}

func TestASecurityNoticeReachesTheOwnersOfOutdatedAgents(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	// Acme runs an outdated agent and one that never connected; it has an owner and a member (members aren't emailed).
	acme, owner := e.ownedOrg(t, "agency")
	if _, err := e.pool.Exec(ctx, `UPDATE organizations SET name = 'Acme' WHERE id = $1`, acme); err != nil {
		t.Fatal(err)
	}
	e.member(t, acme, "member")
	office, _ := e.create(t, acme, "Office")
	e.reports(t, office.ID, "1.0.1")
	e.create(t, acme, "Lab")
	// Hooli runs an old agent too.
	hooli := e.org(t, "pro")
	second := e.member(t, hooli, "owner")
	plant, _ := e.create(t, hooli, "Plant")
	e.reports(t, plant.ID, "1.0.0")
	// Globex has already updated, and Initech has no private location: neither hears about it.
	globex := e.org(t, "pro")
	e.member(t, globex, "owner")
	warehouse, _ := e.create(t, globex, "Warehouse")
	e.reports(t, warehouse.ID, "1.0.3")
	e.member(t, e.org(t, "pro"), "owner")
	// Nor does an organization whose only outdated location was deleted.
	gone := e.org(t, "pro")
	e.member(t, gone, "owner")
	old, _ := e.create(t, gone, "Old office")
	if err := e.svc.Delete(ctx, gone, old.ID); err != nil {
		t.Fatal(err)
	}

	draft := privatelocations.AdvisoryDraft{Title: "Agent could follow a redirect to a denied address", FixedVersion: "1.0.3",
		Details: "Before 1.0.3, a redirect could reach an address the agent's deny list refused.\n\nWe have no sign it was used."}
	p, err := privatelocations.PreviewAdvisory(ctx, e.pool, "http://app.test", draft)
	if err != nil || p.Organizations != 2 || p.Recipients != 2 || !strings.Contains(p.Message.Subject, draft.Title) {
		t.Fatalf("preview: %+v (%v)", p, err)
	}
	if _, err := privatelocations.SendAdvisory(ctx, e.pool, draft, e.user, 3); !errors.Is(err, privatelocations.ErrAdvisoryRecipientsChanged) {
		t.Fatalf("a stale preview: %v", err)
	}
	a, err := privatelocations.SendAdvisory(ctx, e.pool, draft, e.user, 2)
	if err != nil || a.Recipients != 2 || a.FinishedAt != nil {
		t.Fatalf("send: %+v (%v)", a, err)
	}
	// A second notice (a double click) waits until this one is sent.
	if _, err := privatelocations.SendAdvisory(ctx, e.pool, draft, e.user, 2); !errors.Is(err, privatelocations.ErrAdvisorySending) {
		t.Fatalf("a second notice while sending: %v", err)
	}

	mail := &email.Memory{}
	job := privatelocations.NewAdvisoryJob(e.pool, mail, privatelocations.AdvisoryConfig{AppBaseURL: "http://app.test"}, slog.Default())
	for i, want := range []bool{true, true, false} {
		if more, err := job.RunOne(ctx); err != nil || more != want {
			t.Fatalf("run %d: %v (%v)", i, more, err)
		}
	}
	msgs := mail.Messages()
	if len(msgs) != 2 {
		t.Fatalf("sent %d emails", len(msgs))
	}
	byTo := map[string]string{}
	for _, m := range msgs {
		byTo[m.To] = m.Text
		for _, want := range []string{"We have no sign it was used.", "version 1.0.3 or later", "http://app.test/private-locations", "can't be turned off"} {
			if !strings.Contains(m.Text, want) {
				t.Errorf("the email to %s lacks %q:\n%s", m.To, want, m.Text)
			}
		}
	}
	// Each owner hears about their own organization's agents only.
	for to, want := range map[string][]string{owner: {"Acme runs", "Office: version 1.0.1", "Lab: no version reported yet"}, second: {"Plant: version 1.0.0"}} {
		text, ok := byTo[to]
		if !ok {
			t.Fatalf("no email to %s: %v", to, byTo)
		}
		for _, w := range want {
			if !strings.Contains(text, w) {
				t.Errorf("the email to %s lacks %q:\n%s", to, w, text)
			}
		}
		for _, other := range []string{"Warehouse", map[string]string{owner: "Plant", second: "Office"}[to]} {
			if strings.Contains(text, other) {
				t.Errorf("the email to %s names %q:\n%s", to, other, text)
			}
		}
	}
	list, err := privatelocations.ListAdvisories(ctx, e.pool)
	if err != nil || len(list) != 1 || list[0].Sent != 2 || list[0].FinishedAt == nil {
		t.Fatalf("after sending: %+v (%v)", list, err)
	}
	// Once it is finished, the next notice can go out.
	if _, err := privatelocations.SendAdvisory(ctx, e.pool, draft, e.user, 2); err != nil {
		t.Fatalf("the next notice: %v", err)
	}
}

type failingSender struct{}

func (failingSender) Send(context.Context, email.Message) error { return errors.New("smtp down") }

func TestASecurityNoticeGivesUpOnAnAddressAfterItsAttempts(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	org, _ := e.ownedOrg(t, "pro")
	e.create(t, org, "Office")
	draft := privatelocations.AdvisoryDraft{Title: "Fix", Details: "Details.", FixedVersion: "1.0.3"}
	if _, err := privatelocations.SendAdvisory(ctx, e.pool, draft, uuid.Nil, 1); err != nil {
		t.Fatal(err)
	}
	job := privatelocations.NewAdvisoryJob(e.pool, failingSender{}, privatelocations.AdvisoryConfig{MaxAttempts: 2,
		Backoff: func(int) time.Duration { return 0 }}, slog.Default())
	for range 2 {
		if more, err := job.RunOne(ctx); err != nil || !more {
			t.Fatalf("%v (%v)", more, err)
		}
	}
	list, err := privatelocations.ListAdvisories(ctx, e.pool)
	if err != nil || list[0].Failed != 1 || list[0].Sent != 0 || list[0].FinishedAt == nil {
		t.Fatalf("%+v (%v)", list, err)
	}
}

func TestASecurityNoticeNeedsATitleDetailsAndAVersion(t *testing.T) {
	e := newEnv(t)
	for field, d := range map[string]privatelocations.AdvisoryDraft{
		"title":         {Details: "d", FixedVersion: "1.0.3"},
		"details":       {Title: "t", FixedVersion: "1.0.3"},
		"fixed_version": {Title: "t", Details: "d", FixedVersion: "latest"},
	} {
		_, err := privatelocations.PreviewAdvisory(t.Context(), e.pool, "http://app.test", d)
		var ve *validation.Error
		if !errors.As(err, &ve) || ve.Fields[field] == "" {
			t.Errorf("%s: %v", field, err)
		}
	}
}
