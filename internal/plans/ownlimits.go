package plans

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// OwnLimit is a limit that can be raised for one account, in place of its plan's: a row of account_limits, set on the staff page.
type OwnLimit struct {
	Name string // the plans column, and account_limits.name
	Kind string // the LimitError it goes with
	Max  int    // the most staff can set, so a typing mistake is refused
	of   func(*Plan) *int
}

// The most monitors, and the most private locations, any account can be given. They also bound what one request may list.
const (
	MaxOwnMonitors         = 10_000
	MaxOwnPrivateLocations = 100
)

// OwnLimits are the limits that can be raised for one account, in the order the staff page lists them.
var OwnLimits = []OwnLimit{
	{"max_monitors", LimitMonitors, MaxOwnMonitors, func(p *Plan) *int { return &p.MaxMonitors }},
	{"max_checks_per_minute", LimitCheckRate, 1_000_000, func(p *Plan) *int { return p.MaxChecksPerMinute }},
	{"max_team_members", LimitTeamMembers, 1_000, func(p *Plan) *int { return &p.MaxTeamMembers }},
	{"max_status_pages", LimitStatusPages, 1_000, func(p *Plan) *int { return &p.MaxStatusPages }},
	{"max_status_page_domains", LimitPageDomains, 1_000, func(p *Plan) *int { return &p.MaxStatusPageDomains }},
	{"max_client_links", LimitClientLinks, 1_000, func(p *Plan) *int { return &p.MaxClientLinks }},
	{"max_domains", LimitDomains, 10_000, func(p *Plan) *int { return &p.MaxDomains }},
	{"max_workflows", LimitWorkflows, MaxOwnMonitors, func(p *Plan) *int { return &p.MaxWorkflows }},
	{"max_private_locations", LimitPrivateLocs, MaxOwnPrivateLocations, func(p *Plan) *int { return &p.MaxPrivateLocations }},
	{"max_ai_analyses", LimitAIAnalyses, 1_000_000, func(p *Plan) *int { return &p.MaxAIAnalyses }},
}

// Of is the limit in plan p, or nil when p has no such limit.
func (l OwnLimit) Of(p Plan) *int { return l.of(&p) }

// ownLimitsSQL is the limits raised for subscription s, as a JSON object of name to value, or null when it has none. Rows of a plan the account
// has left don't count.
const ownLimitsSQL = `(SELECT jsonb_object_agg(l.name, l.value) FROM account_limits l WHERE l.organization_id = s.organization_id AND l.plan_id = s.plan_id)`

// withOwn is the plan with an account's own limits in place of the plan's. They only ever raise a limit, and only one the plan has.
func (p Plan) withOwn(own map[string]int) Plan {
	for _, l := range OwnLimits {
		v, ok := own[l.Name]
		if at := l.of(&p); ok && at != nil && v > *at {
			if l.Name == "max_checks_per_minute" {
				p.MaxChecksPerMinute = &v
			} else {
				*at = v
			}
			if p.own == nil {
				p.own = map[string]bool{}
			}
			p.own[l.Kind] = true
		}
	}
	return p
}

// LimitsOf is the plan whose limits apply to the organization before any of its own, and its own: for the staff page, which shows both.
func LimitsOf(ctx context.Context, db DB, orgID uuid.UUID) (Plan, map[string]int, error) {
	var status string
	var own map[string]int
	p, err := scanPlan(db.QueryRow(ctx, `SELECT `+planCols+`, s.status, `+ownLimitsSQL+`
		FROM subscriptions s JOIN plans p ON p.id = s.plan_id WHERE s.organization_id = $1`, orgID), &status, &own)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !GrantsPaidAccess(status) {
		p, err = byCode(ctx, db, FreeCode)
		return p, nil, err
	}
	return p, own, err
}
