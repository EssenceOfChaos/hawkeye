package imports

import (
	"encoding/json"
	"strings"
	"testing"
)

func gapPreview() Preview {
	return Preview{
		Items: []Item{
			{Ref: "ur:monitor:1", Kind: KindMonitor, Name: "Shop front", Outcome: OutcomeChanged, Changes: []Change{
				{Reason: ReasonTimeoutCapped, Text: "a"}, {Reason: ReasonTimeoutCapped, Text: "b"}, {Text: "no reason"}}},
			{Ref: "ur:monitor:2", Kind: KindMonitor, Name: "https://shop.example.com/health", Outcome: OutcomeAsk},
		},
		Questions: []Question{
			{ID: "q1", Reason: ReasonPing, About: []string{"ur:monitor:2", "ur:monitor:3", "ur:monitor:4"}, Options: twoOptions()},
			{ID: "q2", Reason: ReasonPortNotSupported, About: []string{"ur:monitor:5"}, Options: twoOptions()},
		},
		Notes: []Note{
			{Reason: ReasonSSLErrorsIgnored, About: []string{"ur:monitor:1", "ur:monitor:2"}},
			{Reason: ReasonOverMonitorLimit},
			{Text: "no reason"},
		},
	}
}

func twoOptions() []Option {
	return []Option{{Value: OptionMove, Label: "Move", Recommended: true}, {Value: OptionSkip, Label: "Leave it out"}}
}

func TestCountGapsCountsItemsOncePerReason(t *testing.T) {
	g := CountGaps(gapPreview())
	want := Gaps{ReasonTimeoutCapped: {Items: 1}, ReasonPing: {Items: 3}, ReasonPortNotSupported: {Items: 1},
		ReasonSSLErrorsIgnored: {Items: 2}, ReasonOverMonitorLimit: {Items: 1}}
	if len(g) != len(want) {
		t.Fatalf("gaps %v", g)
	}
	for r, w := range want {
		if g[r] != w {
			t.Errorf("%s: %+v, want %+v", r, g[r], w)
		}
	}
}

func TestWithChoices(t *testing.T) {
	p := gapPreview()
	g := CountGaps(p)
	got := g.WithChoices(p, Answers{"q1": OptionMove, "q2": OptionSkip})
	if got[ReasonPing].Moved != 3 || got[ReasonPortNotSupported].Left != 1 || got[ReasonPing].Items != 3 {
		t.Errorf("with choices: %v", got)
	}
	if g[ReasonPing].Moved != 0 {
		t.Error("the original is unchanged")
	}
}

func TestGapsHoldNoIdentifiers(t *testing.T) {
	raw, _ := json.Marshal(CountGaps(gapPreview()))
	for _, s := range []string{"Shop front", "shop.example.com", "ur:monitor"} {
		if strings.Contains(string(raw), s) {
			t.Errorf("gaps contain %q: %s", s, raw)
		}
	}
}

func TestAnnotate(t *testing.T) {
	p := Preview{Notes: []Note{}}
	for i, o := range []string{OutcomeAsIs, OutcomeChanged, OutcomeCantMove, OutcomeAsk, OutcomeAsIs, OutcomeAsIs} {
		p.Items = append(p.Items, Item{Ref: "ur:monitor:" + string(rune('a'+i)), Kind: KindMonitor, Outcome: o})
	}
	for _, r := range []string{"ur:contact:1", "ur:integration:2", "ur:integration:3"} {
		p.Items = append(p.Items, Item{Ref: r, Kind: KindDestination, Outcome: OutcomeAsIs})
	}
	p.Items = append(p.Items, Item{Ref: "ur:status_page:9", Kind: KindStatusPage, Outcome: OutcomeAsIs})

	q := p
	q.Notes = []Note{}
	Annotate(&q, Usage{MonitorsLeft: 3, StatusPagesLeft: -1, DestinationsLeft: 1})
	byReason := map[Reason][]string{}
	for _, n := range q.Notes {
		byReason[n.Reason] = n.About
	}
	if got := byReason[ReasonOverMonitorLimit]; len(got) != 2 || got[0] != "ur:monitor:e" || got[1] != "ur:monitor:f" {
		t.Errorf("monitors over the limit: %v (notes %+v)", got, q.Notes)
	}
	if got := byReason[ReasonOverDestinationLimit]; len(got) != 2 || got[0] != "ur:integration:2" {
		t.Errorf("destinations over the limit: %v", got)
	}
	if _, ok := byReason[ReasonOverStatusPageLimit]; ok {
		t.Error("no status page limit")
	}

	r := p
	r.Notes = []Note{}
	Annotate(&r, Usage{MonitorsLeft: -1, StatusPagesLeft: 0, DestinationsLeft: -1})
	if len(r.Notes) != 1 || r.Notes[0].Reason != ReasonOverStatusPageLimit || !strings.Contains(r.Notes[0].Text, "room for 0 more") {
		t.Errorf("notes: %+v", r.Notes)
	}
}

func TestCountGapsAddsRuns(t *testing.T) {
	browser := func(ref string, runs int) Item {
		// The same reason twice on one item counts its runs once.
		return Item{Ref: ref, Kind: KindMonitor, Outcome: OutcomeCantMove, MonthlyRuns: runs,
			Changes: []Change{{Reason: ReasonMonitorTypeBrowser, Text: "a"}, {Reason: ReasonMonitorTypeBrowser, Text: "b"}}}
	}
	g := CountGaps(Preview{Items: []Item{browser("ck:monitor:1", 4320), browser("ck:monitor:2", 720)}})
	if got, want := g[ReasonMonitorTypeBrowser], (Gap{Items: 2, Runs: 5040}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
