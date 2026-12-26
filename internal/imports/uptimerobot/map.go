package uptimerobot

import (
	"fmt"
	"strings"
	"time"

	"hawkeye/internal/imports"
	"hawkeye/internal/plans"
)

// Source names UptimeRobot in a preview and in item refs ("ur:monitor:1023").
const Source = "uptimerobot"

// ImportTag is put on every imported monitor, so they can be found, paused or removed together.
const ImportTag = "uptimerobot"

// Target is what the mapping needs to know about the organization importing: its plan decides intervals, TCP, maintenance windows and
// status page domains. What the organization already has (its monitors, destinations, limits used) is checked when applying. Plans (every
// plan on sale) and Now let the preview compare prices (savings.go); without them it doesn't.
type Target struct {
	Plan  plans.Plan
	Plans []plans.Plan
	Now   time.Time
}

// mapper holds one mapping in progress.
type mapper struct {
	a        *Account
	t        Target
	p        *imports.Preview
	s        imports.Secrets
	groups   map[int64]string
	dest     map[int64]string // UptimeRobot contact or integration id -> the ref of the destination it moves to
	madeGET  []string         // refs of monitors with no method set, moved as GET
	sslNoted []string         // refs of monitors that didn't verify certificates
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
	m := &mapper{a: a, t: t, p: &p, s: imports.Secrets{}, groups: map[int64]string{}, dest: map[int64]string{}}
	for _, g := range a.Groups {
		m.groups[g.ID] = g.Name
	}
	for _, c := range a.Contacts {
		m.contact(c)
	}
	for _, in := range a.Integrations {
		m.integration(in)
	}
	for _, mon := range a.Monitors {
		m.monitor(mon)
	}
	moved := m.movedMonitors()
	for _, w := range a.Maintenance {
		m.maintenance(w, moved)
	}
	for _, sp := range a.StatusPages {
		m.statusPage(sp, moved)
	}
	m.notes()
	return p, m.s
}

func ref(kind string, id int64) string { return fmt.Sprintf("ur:%s:%d", kind, id) }

// add appends an item and returns its index; the outcome follows from its changes unless it is set already.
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

// notes are said once for the whole import.
func (m *mapper) notes() {
	if n := len(m.madeGET); n > 0 {
		m.p.Notes = append(m.p.Notes, imports.Note{About: m.madeGET, Text: fmt.Sprintf(
			"%s had no request method set in UptimeRobot (HEAD on its Free plan) and will use GET. Switch any back to HEAD if you chose it on purpose.",
			plural(n, "monitor"))})
	}
	if n := len(m.a.Unreadable); n > 0 {
		verb, them := "aren't", "them"
		if n == 1 {
			verb, them = "isn't", "it"
		}
		m.p.Notes = append(m.p.Notes, imports.Note{Text: fmt.Sprintf("%s couldn't be read and %s listed: %s. Add %s in HawkEye by hand.",
			plural(n, "monitor"), verb, strings.Join(m.a.Unreadable, ", "), them)})
	}
	if len(m.sslNoted) > 0 {
		m.p.Notes = append(m.p.Notes, imports.Note{Reason: imports.ReasonSSLErrorsIgnored, About: m.sslNoted,
			Text: "HawkEye always checks certificates: a site with an invalid certificate will now fail its check."})
	}
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
