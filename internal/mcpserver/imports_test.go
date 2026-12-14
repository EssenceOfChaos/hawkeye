package mcpserver

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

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
