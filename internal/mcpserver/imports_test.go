package mcpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/imports"
)

func TestPreviewOutCapsItemsButKeepsEveryQuestion(t *testing.T) {
	p := imports.Preview{Source: "uptimerobot", Notes: []imports.Note{{Text: "a note"}}}
	var aboutA, aboutB []string
	for i := range 250 {
		ref := fmt.Sprintf("ur:monitor:%d", i)
		outcome := imports.OutcomeAsIs
		switch {
		case i < 120:
			outcome, aboutA = imports.OutcomeAsk, append(aboutA, ref)
		case i < 240:
			outcome, aboutB = imports.OutcomeAsk, append(aboutB, ref)
		}
		p.Items = append(p.Items, imports.Item{Ref: ref, Kind: imports.KindMonitor, Name: fmt.Sprintf("Site %d", i), Outcome: outcome})
	}
	opts := []imports.Option{{Value: imports.OptionMove, Label: "Check the website instead", Recommended: true}, {Value: imports.OptionSkip, Label: "Leave them out"}}
	p.Questions = []imports.Question{{ID: "q1", Text: "Pings?", About: aboutA, Options: opts}, {ID: "q2", Text: "Ports?", About: aboutB, Options: opts}}
	st := imports.Stored{ID: uuid.New(), Source: "uptimerobot", Preview: p}

	out := previewOut(st, "https://app.test/monitors/import/uptimerobot?import=x", 200)
	if out.ItemsShown != 200 || out.ItemsTotal != 250 || len(out.Items) != 200 {
		t.Errorf("items: shown %d of %d (%d listed)", out.ItemsShown, out.ItemsTotal, len(out.Items))
	}
	if len(out.Questions) != 2 || len(out.Questions[0].About) != 120 || len(out.Questions[1].About) != 120 || out.Questions[0].About[119] != "Site 119" {
		t.Errorf("questions: %+v", out.Questions)
	}
	if out.Questions[0].Options[0].Value != imports.OptionMove || !out.Questions[0].Options[0].Recommended {
		t.Errorf("options: %+v", out.Questions[0].Options)
	}
	if out.Counts.Ask != 240 || out.Counts.AsIs != 10 || out.Counts.Changed != 0 || out.Counts.CantMove != 0 {
		t.Errorf("counts: %+v", out.Counts)
	}
	if len(out.Notes) != 1 || out.Applied || out.Result != nil {
		t.Errorf("notes or result: %+v", out)
	}
}

func TestResultOutHasNoSecrets(t *testing.T) {
	r := imports.Result{Created: []imports.ResultItem{{Ref: "ur:integration:5", Kind: imports.KindDestination, Name: "Deploy hook"}},
		ToDo: []string{}, WebhookSecrets: map[string]string{"ur:integration:5": "whsec-test"}}
	raw, _ := json.Marshal(resultOut(r))
	if strings.Contains(string(raw), "whsec-test") || strings.Contains(string(raw), "webhook_secrets") || !strings.Contains(string(raw), "add it again") {
		t.Errorf("result for Claude: %s", raw)
	}
}

func TestPreviewOutSaysWhenStillApplying(t *testing.T) {
	now := time.Now()
	running := previewOut(imports.Stored{ID: uuid.New(), AppliedAt: &now}, "u", 200)
	if !running.Applied || !running.Applying || running.Result != nil {
		t.Errorf("an apply still running: applied %v applying %v", running.Applied, running.Applying)
	}
	done := previewOut(imports.Stored{ID: uuid.New(), AppliedAt: &now, Result: &imports.Result{}}, "u", 200)
	if !done.Applied || done.Applying || done.Result == nil {
		t.Errorf("a finished apply: applied %v applying %v", done.Applied, done.Applying)
	}
}

// Claude gets the comparison's words, the same as the page, and only while the preview can still be applied.
func TestPreviewOutPassesOnTheComparison(t *testing.T) {
	sv := &imports.Savings{Title: "It looks like you could save $9 a month by switching!",
		Text: "The listed price for UptimeRobot Solo with 50 monitors is $28 a month.", Footnote: "UptimeRobot's monthly list price."}
	open := previewOut(imports.Stored{ID: uuid.New(), Preview: imports.Preview{Savings: sv}}, "u", 200)
	if open.Savings == nil || open.Savings.Title != sv.Title || open.Savings.Text != sv.Text || open.Savings.Footnote != sv.Footnote {
		t.Errorf("open preview: %+v", open.Savings)
	}
	now := time.Now()
	if done := previewOut(imports.Stored{ID: uuid.New(), Preview: imports.Preview{Savings: sv}, AppliedAt: &now}, "u", 200); done.Savings != nil {
		t.Errorf("an applied import still compares prices: %+v", done.Savings)
	}
	if none := previewOut(imports.Stored{ID: uuid.New()}, "u", 200); none.Savings != nil {
		t.Errorf("no comparison in the preview, but one shown: %+v", none.Savings)
	}
}

func TestImportRefusalSaysWhatToDoNext(t *testing.T) {
	cases := []struct {
		err  error
		want []string
	}{
		{imports.ErrNotFound, []string{"wasn't found", "get_import_preview"}},
		{imports.ErrApplied, []string{"still running", "get_import_preview"}},
		{imports.ErrExpired, []string{"expired", "start_import"}},
		{fmt.Errorf("%w: %w", imports.ErrSecretsUnreadable, errors.New("bad seal")), []string{"nothing was imported", "start_import"}},
	}
	for _, c := range cases {
		msg, ok := asRefusal(importRefusal(c.err, imports.SourceInfo{ID: "uptimerobot", Name: "UptimeRobot"}))
		if !ok {
			t.Errorf("%v: not a refusal", c.err)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(msg, w) {
				t.Errorf("%v: %q lacks %q", c.err, msg, w)
			}
		}
	}
	other := errors.New("database down")
	if importRefusal(other, imports.SourceInfo{ID: "uptimerobot", Name: "UptimeRobot"}) != other {
		t.Error("an unexpected error should pass through, to be logged")
	}
}
