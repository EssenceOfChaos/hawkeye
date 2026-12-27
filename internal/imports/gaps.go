package imports

import (
	"fmt"
	"maps"
	"slices"
)

// Gap is how often one reason came up in an import: the items it touched, and for questions how many the person moved to the suggested
// alternative or left out. Runs is how often those items ran in a month, where the reader works it out (Item.MonthlyRuns). It holds counts only, so it can be kept after the import's details are deleted.
type Gap struct {
	Items int `json:"items"`
	Moved int `json:"moved,omitempty"`
	Left  int `json:"left,omitempty"`
	Runs  int `json:"runs,omitempty"`
}

// Gaps is an import's count per reason.
type Gaps map[Reason]Gap

// CountGaps counts, per reason, the distinct items it touches: through an item's changes, a question or a note. A note about nothing in
// particular (an over-limit note without refs) counts once.
func CountGaps(p Preview) Gaps {
	seen := map[Reason]map[string]bool{}
	mark := func(r Reason, ref string) {
		if r == "" {
			return
		}
		if seen[r] == nil {
			seen[r] = map[string]bool{}
		}
		seen[r][ref] = true
	}
	runs := map[string]int{}
	for _, it := range p.Items {
		runs[it.Ref] = it.MonthlyRuns
		for _, c := range it.Changes {
			mark(c.Reason, it.Ref)
		}
	}
	for _, q := range p.Questions {
		for _, ref := range q.About {
			mark(q.Reason, ref)
		}
	}
	for _, n := range p.Notes {
		if len(n.About) == 0 {
			mark(n.Reason, "")
		}
		for _, ref := range n.About {
			mark(n.Reason, ref)
		}
	}
	g := Gaps{}
	for r, refs := range seen {
		gap := Gap{Items: len(refs)}
		for ref := range refs {
			gap.Runs += runs[ref]
		}
		g[r] = gap
	}
	return g
}

// WithChoices returns a copy of g with each question's answer counted: moved to the suggested alternative, or left out.
func (g Gaps) WithChoices(p Preview, a Answers) Gaps {
	out := maps.Clone(g)
	if out == nil {
		out = Gaps{}
	}
	for _, q := range p.Questions {
		gap := out[q.Reason]
		switch a[q.ID] {
		case OptionMove, OptionSlow:
			gap.Moved += len(q.About)
		case OptionSkip:
			gap.Left += len(q.About)
		default:
			continue
		}
		out[q.Reason] = gap
	}
	return out
}

// Usage is how much room the importing organization's plan has left; -1 means no limit.
type Usage struct {
	MonitorsLeft, StatusPagesLeft, DestinationsLeft int
}

// Annotate adds a note for each kind of item that won't all fit, naming the items past the limit in preview order, so the person can choose
// which to leave out before applying.
func Annotate(p *Preview, u Usage) {
	over := func(kind string, left int, reason Reason, format string) {
		if left < 0 {
			return
		}
		var refs []string
		for _, it := range p.Items {
			if it.Kind == kind && it.Outcome != OutcomeCantMove {
				refs = append(refs, it.Ref)
			}
		}
		if len(refs) <= left {
			return
		}
		past := slices.Clone(refs[left:])
		p.Notes = append(p.Notes, Note{Reason: reason, About: past, Text: fmt.Sprintf(format, left, len(past))})
	}
	over(KindMonitor, u.MonitorsLeft, ReasonOverMonitorLimit, "Your plan has room for %d more monitors; %d won't fit. Leave some out, or upgrade.")
	over(KindStatusPage, u.StatusPagesLeft, ReasonOverStatusPageLimit, "Your plan has room for %d more status pages; %d won't fit.")
	over(KindDestination, u.DestinationsLeft, ReasonOverDestinationLimit, "HawkEye takes %d more alert destinations; %d won't fit.")
}
