// Package imports holds what every import from another monitoring service shares: the preview a person reviews before anything is created,
// its questions, and the reasons something doesn't move 1:1. Each service has a reader in a subpackage (uptimerobot) that fills a Preview.
// Design: docs/plan-uptimerobot-import.md.
package imports

import (
	"fmt"
	"slices"

	"hawkeye/internal/maintenance"
	"hawkeye/internal/monitors"
)

// Kinds of item.
const (
	KindMonitor     = "monitor"
	KindDestination = "destination"
	KindMaintenance = "maintenance_window"
	KindStatusPage  = "status_page"
)

// Outcomes: how an item moves.
const (
	OutcomeAsIs     = "as_is"     // exactly as it was
	OutcomeChanged  = "changed"   // with the changes listed
	OutcomeAsk      = "ask"       // only if the person agrees to a question about it
	OutcomeCantMove = "cant_move" // not at all; Changes says why
)

// The answers to a question: take the alternative the preview prepared, or leave the items out. A question about requests that change data
// (ReasonWriteInterval) also offers OptionSlow: move them, checked at the usual 5 minutes instead of the speed prepared.
const (
	OptionMove = "move"
	OptionSlow = "slow"
	OptionSkip = "skip"
)

// Preview is what an import would create. It never holds a password, token or webhook address: those are in Secrets, keyed by item ref, so
// the preview can be shown to the person and to Claude.
type Preview struct {
	Source    string     `json:"source"`
	Items     []Item     `json:"items"`
	Questions []Question `json:"questions"`
	Notes     []Note     `json:"notes"`
	Savings   *Savings   `json:"savings,omitempty"`
}

// Savings compares the other service's monthly list price for the person's plan with the cheapest HawkEye plan that holds everything the
// import would create (docs/plan-uptimerobot-savings.md). It is set only when it should be shown: HawkEye is cheaper and the price is known.
// Title, Text and Footnote are the words to show, so the page and Claude say the same thing.
type Savings struct {
	TheirPlan           string `json:"their_plan"`
	TheirMonitorLimit   int    `json:"their_monitor_limit"`
	TheirMonthlyCents   int    `json:"their_monthly_cents"`
	HawkEyePlan         string `json:"hawkeye_plan"`
	HawkEyePlanName     string `json:"hawkeye_plan_name"`
	HawkEyeMonthlyCents int    `json:"hawkeye_monthly_cents"`
	Monitors            int    `json:"monitors"`
	PricesCheckedOn     string `json:"prices_checked_on"`
	Title               string `json:"title"`
	Text                string `json:"text"`
	Footnote            string `json:"footnote"`
}

// Secrets are the values an import moves but never shows, keyed by the ref of the item they belong to.
type Secrets map[string]string

// Item is one thing in the other service and what it becomes here. Exactly one draft is set, matching Kind; a draft is still set for an item
// that asks (it is the prepared alternative), and may be nil for one that can't move.
type Item struct {
	Ref         string            `json:"ref"` // the source and its ID, such as "ur:monitor:1023"
	Kind        string            `json:"kind"`
	Name        string            `json:"name"`
	Outcome     string            `json:"outcome"`
	Changes     []Change          `json:"changes"`
	Paused      bool              `json:"paused"`
	MonthlyRuns int               `json:"monthly_runs,omitempty"` // how often it ran in a month, for items counted by it (CountGaps)
	Monitor     *MonitorDraft     `json:"monitor,omitempty"`
	Destination *DestinationDraft `json:"destination,omitempty"`
	Maintenance *MaintenanceDraft `json:"maintenance_window,omitempty"`
	StatusPage  *StatusPageDraft  `json:"status_page,omitempty"`
}

// Change is one way an item differs from the original, in a short sentence. Reason is empty when it isn't a gap worth counting (a heartbeat's
// new ping address, for example).
type Change struct {
	Reason Reason `json:"reason,omitempty"`
	Text   string `json:"text"`
}

// Question is a decision the person makes about the items it is About, one question per reason.
type Question struct {
	ID      string   `json:"id"`
	Reason  Reason   `json:"reason"`
	About   []string `json:"about"`
	Text    string   `json:"text"`
	Options []Option `json:"options"`
}

type Option struct {
	Value       string `json:"value"`
	Label       string `json:"label"`
	Recommended bool   `json:"recommended"`
}

// Note is said once for the whole import rather than on every item (HawkEye always verifies certificates, for example).
type Note struct {
	Reason Reason   `json:"reason,omitempty"`
	Text   string   `json:"text"`
	About  []string `json:"about,omitempty"`
}

// MonitorDraft is the monitor to create. Input.Auth.Secret is always nil here: HasSecret says one is held in Secrets. Tags are names (created
// if missing); Destinations are refs of destination items. ToDo is what the person must do once the monitor is made ("enter its password, then
// resume the monitor."); the result says it after the monitor's name.
type MonitorDraft struct {
	Input        monitors.CreateInput `json:"input"`
	Tags         []string             `json:"tags"`
	Destinations []string             `json:"destinations"`
	HasSecret    bool                 `json:"has_secret"`
	ToDo         string               `json:"to_do,omitempty"`
}

// DestinationDraft is an alert destination. Email shows the address; for any other channel the target (a webhook address, a routing key) is
// held in Secrets and HasSecret is true.
type DestinationDraft struct {
	Channel   string `json:"channel"`
	Label     string `json:"label"`
	Email     string `json:"email,omitempty"`
	HasSecret bool   `json:"has_secret"`
}

// MaintenanceDraft is a maintenance window; Monitors are refs of monitor items (Input.MonitorIDs is filled when applying).
type MaintenanceDraft struct {
	Input    maintenance.Input `json:"input"`
	Monitors []string          `json:"monitors"`
}

// StatusPageDraft is a status page, created unpublished.
type StatusPageDraft struct {
	Name         string   `json:"name"`
	CustomDomain string   `json:"custom_domain,omitempty"`
	AllMonitors  bool     `json:"all_monitors"`
	Monitors     []string `json:"monitors"`
}

// Ask puts the item ref under the question for reason (one question per reason, numbered in order of first use) and makes the item an ask.
// text is the question; moveLabel names the prepared alternative, recommended unless one of more is;
// more are the options between it and leaving the items out.
func (p *Preview) Ask(reason Reason, ref, text, moveLabel string, more ...Option) {
	for i := range p.Items {
		if p.Items[i].Ref == ref {
			p.Items[i].Outcome = OutcomeAsk
		}
	}
	for i := range p.Questions {
		if q := &p.Questions[i]; q.Reason == reason {
			q.About = append(q.About, ref)
			q.Text = text
			q.Options[0].Label = moveLabel
			q.Options[len(q.Options)-1].Label = leaveOut(len(q.About))
			return
		}
	}
	other := slices.ContainsFunc(more, func(o Option) bool { return o.Recommended })
	options := append([]Option{{Value: OptionMove, Label: moveLabel, Recommended: !other}}, more...)
	p.Questions = append(p.Questions, Question{
		ID: fmt.Sprintf("q%d", len(p.Questions)+1), Reason: reason, About: []string{ref}, Text: text,
		Options: append(options, Option{Value: OptionSkip, Label: leaveOut(1)}),
	})
}

func leaveOut(n int) string {
	if n == 1 {
		return "Leave it out"
	}
	return "Leave them out"
}
