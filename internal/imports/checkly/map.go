package checkly

import (
	"fmt"
	"strings"
	"time"

	"hawkeye/internal/imports"
	"hawkeye/internal/plans"
)

// ImportTag is put on every imported monitor, so they can be found, paused or removed together.
const ImportTag = "checkly"

// Target is what the mapping needs to know about the organization importing and the server it is on. Regions is the server's region codes,
// primary first. Plans (every plan on sale) and Now let the preview compare prices; without them it doesn't.
type Target struct {
	Plan    plans.Plan
	Plans   []plans.Plan
	Regions []string
	Now     time.Time
}

// mapper holds one mapping in progress.
type mapper struct {
	a         *Account
	t         Target
	p         *imports.Preview
	s         imports.Secrets
	groups    map[int64]Group
	sslNoted  []string            // refs of monitors that didn't verify certificates
	checkDest map[string][]string // Checkly check ID -> refs of the destinations it alerts
	groupDest map[int64][]string  // the same for a group
	checked   bool                // a monitor HawkEye checks itself moves, so the note on retries applies
}

// Map turns an account into a preview and the secrets to move with it. It is pure: it reads nothing and changes nothing.
func Map(a *Account, t Target) (imports.Preview, imports.Secrets) {
	p, s := mapAccount(a, t)
	p.Savings = t.savings(a)
	return p, s
}

// mapAccount is Map without the price comparison, which maps the account again for each plan.
func mapAccount(a *Account, t Target) (imports.Preview, imports.Secrets) {
	p := imports.Preview{Source: Source, Items: []imports.Item{}, Questions: []imports.Question{}, Notes: []imports.Note{}}
	m := &mapper{a: a, t: t, p: &p, s: imports.Secrets{}, groups: groupsByID(a),
		checkDest: map[string][]string{}, groupDest: map[int64][]string{}}
	for _, c := range a.Channels { // before the checks, which name the destinations they alert
		m.channel(c)
	}
	for _, c := range a.Checks {
		m.check(c)
	}
	for _, w := range a.Maintenance {
		m.maintenance(w)
	}
	for _, sp := range a.StatusPages {
		m.statusPage(sp)
	}
	m.notes()
	return p, m.s
}

func groupsByID(a *Account) map[int64]Group {
	out := map[int64]Group{}
	for _, g := range a.Groups {
		out[g.ID] = g
	}
	return out
}

func ref(kind, id string) string { return "ck:" + kind + ":" + id }

// add appends an item; the outcome follows from its changes unless it is set already.
func (m *mapper) add(it imports.Item) {
	if it.Outcome == "" {
		it.Outcome = imports.OutcomeAsIs
		if len(it.Changes) > 0 {
			it.Outcome = imports.OutcomeChanged
		}
	}
	if it.Changes == nil {
		it.Changes = []imports.Change{}
	}
	m.p.Items = append(m.p.Items, it)
}

// finish adds the item, then asks its queued questions (Ask changes only items already added).
func (m *mapper) finish(it imports.Item, ask []func()) {
	m.add(it)
	for _, a := range ask {
		a()
	}
}

// notes are said once for the whole import.
func (m *mapper) notes() {
	m.refused()
	if n := len(m.a.Unreadable); n > 0 {
		verb, them := "aren't", "them"
		if n == 1 {
			verb, them = "isn't", "it"
		}
		m.p.Notes = append(m.p.Notes, imports.Note{Text: fmt.Sprintf("%s couldn't be read and %s listed: %s. Add %s in HawkEye by hand.",
			plural(n, "thing"), verb, strings.Join(m.a.Unreadable, ", "), them)})
	}
	if len(m.sslNoted) > 0 {
		m.p.Notes = append(m.p.Notes, imports.Note{Reason: imports.ReasonSSLErrorsIgnored, About: m.sslNoted,
			Text: "HawkEye always checks certificates: a site with an invalid certificate will now fail its check."})
	}
	if m.checked {
		m.p.Notes = append(m.p.Notes, imports.Note{
			Text: "Checkly's retry settings don't move: HawkEye confirms a failure with another check before it opens an incident."})
	}
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func seconds(s int) string {
	switch {
	case s%86400 == 0:
		return plural(s/86400, "day")
	case s%3600 == 0:
		return plural(s/3600, "hour")
	case s%60 == 0:
		return plural(s/60, "minute")
	}
	return plural(s, "second")
}

// truncate cuts s to at most n characters.
func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
