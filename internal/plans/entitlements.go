package plans

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// Limit kinds reported in LimitError.
const (
	LimitMonitors       = "monitors"
	LimitCheckInterval  = "check_interval"
	LimitTeamMembers    = "team_members"
	LimitMaintenance    = "maintenance_windows"
	LimitRegions        = "regions"
	LimitDomains        = "domains"
	LimitStatusPages    = "status_pages"
	LimitPageBranding   = "status_page_branding"
	LimitWhiteLabel     = "status_page_white_label"
	LimitReports        = "reports"
	LimitBrandedReports = "branded_reports"
	LimitAPIWrite       = "api_write"
	LimitWorkflows      = "workflows"
	LimitWorkflowSteps  = "workflow_steps"
	LimitAIDrafts       = "ai_drafts"
	LimitAIAnalyses     = "ai_analyses"
	LimitPageDomains    = "status_page_domains"
	LimitTCP            = "tcp_monitors"
	LimitClientLinks    = "client_links"
	LimitOTLPExport     = "otlp_export"
	LimitPrivateLocs    = "private_locations"
	LimitCheckRate      = "checks_per_minute"
)

// LimitError is returned when an operation exceeds the organization's plan.
type LimitError struct {
	Kind       string
	Limit      int
	Used       int
	Plan       Plan
	Next       *Plan
	UpgradeURL string
}

func (e *LimitError) Error() string { return "plan limit reached: " + e.Kind }

// whose is what a message says includes the limit: the plan, or the account when the limit was raised for it.
func (e *LimitError) whose() string {
	if e.Plan.own[e.Kind] {
		return "Your account"
	}
	return "Your " + e.Plan.Name + " plan"
}

// Message explains the limit and, after a downgrade, how to get back within it. Where no plan is above this one, it says to contact us instead
// of to upgrade.
func (e *LimitError) Message() string {
	if e.Next == nil {
		return strings.ReplaceAll(e.message(), " or upgrade ", " or contact us ")
	}
	return e.message()
}

func (e *LimitError) message() string {
	switch e.Kind {
	case LimitMonitors:
		if e.Used > e.Limit {
			return fmt.Sprintf("%s includes %d monitors but you have %d. Your existing monitors are untouched; "+
				"delete %d or upgrade to add more.", e.whose(), e.Limit, e.Used, e.Used-e.Limit)
		}
		return fmt.Sprintf("%s includes up to %d monitors and all of them are in use.", e.whose(), e.Limit)
	case LimitCheckInterval:
		return fmt.Sprintf("Your %s plan supports a check interval of at least %d seconds.", e.Plan.Name, e.Limit)
	case LimitCheckRate:
		return e.checkRateMessage()
	case LimitTeamMembers:
		if e.Limit <= 1 {
			return fmt.Sprintf("Your %s plan is for one person. Upgrade to invite your team.", e.Plan.Name)
		}
		return fmt.Sprintf("%s includes up to %d team members, counting people you have invited who have not joined yet.", e.whose(), e.Limit)
	case LimitRegions:
		return fmt.Sprintf("Your %s plan can check each monitor from up to %d location%s.", e.Plan.Name, e.Limit, map[bool]string{true: "", false: "s"}[e.Limit == 1])
	case LimitDomains:
		return fmt.Sprintf("%s includes up to %d tracked domains and all of them are in use.", e.whose(), e.Limit)
	case LimitStatusPages:
		if e.Used > e.Limit {
			return fmt.Sprintf("%s includes %d status page%s but you have %d. Your existing pages keep working; delete %d or upgrade to add another.",
				e.whose(), e.Limit, map[bool]string{true: "", false: "s"}[e.Limit == 1], e.Used, e.Used-e.Limit+1)
		}
		if e.Limit == 1 {
			return fmt.Sprintf("Your %s plan includes one status page. Upgrade to give each client or product its own.", e.Plan.Name)
		}
		return fmt.Sprintf("%s includes up to %d status pages and all of them are in use.", e.whose(), e.Limit)
	case LimitClientLinks:
		if e.Limit == 0 {
			return fmt.Sprintf("Client links are not included in your %s plan. Upgrade to give each client a private page with their monitors and reports.", e.Plan.Name)
		}
		if e.Used > e.Limit {
			return fmt.Sprintf("%s includes %d client links but you have %d. Your existing links keep working; revoke %d or upgrade to add another.",
				e.whose(), e.Limit, e.Used, e.Used-e.Limit+1)
		}
		return fmt.Sprintf("%s includes up to %d client links and all of them are in use.", e.whose(), e.Limit)
	case LimitPrivateLocs:
		if e.Limit == 0 {
			return fmt.Sprintf("Private locations are not included in your %s plan. Upgrade to check services inside your own network.", e.Plan.Name)
		}
		if e.Used > e.Limit {
			return fmt.Sprintf("%s includes %d private location%s but you have %d. Your existing ones keep their settings; delete %d or upgrade to add another.",
				e.whose(), e.Limit, map[bool]string{true: "", false: "s"}[e.Limit == 1], e.Used, e.Used-e.Limit+1)
		}
		return fmt.Sprintf("%s includes up to %d private location%s and all of them are in use.", e.whose(), e.Limit, map[bool]string{true: "", false: "s"}[e.Limit == 1])
	case LimitPageDomains:
		if e.Limit == 0 {
			return fmt.Sprintf("Status pages on your own domain are not included in your %s plan. Upgrade to serve each client's page at an address on their own domain.", e.Plan.Name)
		}
		return fmt.Sprintf("%s includes up to %d status pages on your own domains and all of them are in use.", e.whose(), e.Limit)
	case LimitPageBranding:
		return fmt.Sprintf("A logo, accent color and website link on status pages are not included in your %s plan. Upgrade to give each page its client's look.", e.Plan.Name)
	case LimitWhiteLabel:
		return fmt.Sprintf("Hiding \"Powered by HawkEye\" is not included in your %s plan. Upgrade to show status pages under your clients' brands alone.", e.Plan.Name)
	case LimitAPIWrite:
		return fmt.Sprintf("Your %s plan can read data and add monitors through the API, but not make other changes. Upgrade to make every change with API keys.", e.Plan.Name)
	case LimitWorkflows:
		if e.Limit == 0 {
			return fmt.Sprintf("Multi-step API checks are not included in your %s plan. Upgrade to check whole sequences of API requests.", e.Plan.Name)
		}
		if e.Used > e.Limit {
			return fmt.Sprintf("%s includes %d multi-step API check%s but you have %d. Your existing ones keep running; delete %d or upgrade to add another.",
				e.whose(), e.Limit, map[bool]string{true: "", false: "s"}[e.Limit == 1], e.Used, e.Used-e.Limit+1)
		}
		return fmt.Sprintf("%s includes up to %d multi-step API check%s and all of them are in use.", e.whose(), e.Limit, map[bool]string{true: "", false: "s"}[e.Limit == 1])
	case LimitWorkflowSteps:
		return fmt.Sprintf("Your %s plan allows up to %d steps in a multi-step API check.", e.Plan.Name, e.Limit)
	case LimitAIDrafts:
		return fmt.Sprintf("AI-drafted incident updates are not included in your %s plan. Upgrade to have a first draft written for you.", e.Plan.Name)
	case LimitAIAnalyses:
		if e.Limit == 0 {
			return fmt.Sprintf("AI incident analysis is not included in your %s plan. Upgrade to have the likely cause of an outage written for you.", e.Plan.Name)
		}
		return fmt.Sprintf("%s includes %d AI incident analyses a month and all of them are used. More are available from the 1st of next month, or upgrade for more.", e.whose(), e.Limit)
	case LimitMaintenance:
		return fmt.Sprintf("Maintenance windows are not included in your %s plan. Upgrade to silence alerts during planned work.", e.Plan.Name)
	case LimitTCP:
		return "TCP port monitors are included in the Pro and Agency plans."
	case LimitOTLPExport:
		return "Sending HawkEye's spans to your tracing (OTLP export) is included in the Pro and Agency plans."
	case LimitReports:
		return fmt.Sprintf("PDF reports are not included in your %s plan. Upgrade to download a monthly uptime report for each website.", e.Plan.Name)
	case LimitBrandedReports:
		return fmt.Sprintf("Putting your own name and logo on reports is not included in your %s plan. Upgrade to send clients reports with your branding.", e.Plan.Name)
	}
	return "Your plan limit has been reached."
}

// Service answers entitlement questions. Every method takes the DB to use so callers can run
// the check inside the same transaction as the change it guards.
type Service struct {
	upgradeURL string
}

func NewService(appBaseURL string) *Service { return &Service{upgradeURL: appBaseURL + "/billing"} }

func (s *Service) limitError(ctx context.Context, db DB, kind string, limit, used int, p Plan) error {
	next, err := nextPlan(ctx, db, p)
	if err != nil {
		return err
	}
	return &LimitError{Kind: kind, Limit: limit, Used: used, Plan: p, Next: next, UpgradeURL: s.upgradeURL}
}

func (s *Service) Plan(ctx context.Context, db DB, orgID uuid.UUID) (Plan, error) {
	return EffectivePlan(ctx, db, orgID)
}

func (s *Service) GetMonitorLimit(ctx context.Context, db DB, orgID uuid.UUID) (int, error) {
	p, err := EffectivePlan(ctx, db, orgID)
	return p.MaxMonitors, err
}

func (s *Service) GetMinimumCheckInterval(ctx context.Context, db DB, orgID uuid.UUID) (int, error) {
	p, err := EffectivePlan(ctx, db, orgID)
	return p.MinimumCheckIntervalSeconds, err
}

func (s *Service) GetHistoryRetention(ctx context.Context, db DB, orgID uuid.UUID) (days int, err error) {
	p, err := EffectivePlan(ctx, db, orgID)
	return p.HistoryRetentionDays, err
}

func (s *Service) CanExportReports(ctx context.Context, db DB, orgID uuid.UUID) (bool, error) {
	p, err := EffectivePlan(ctx, db, orgID)
	return p.ReportsEnabled, err
}

// CanUseMaintenance returns a *LimitError when the plan does not include maintenance windows. It guards creating one;
// listing and deleting stay available after a downgrade.
func (s *Service) CanUseMaintenance(ctx context.Context, db DB, orgID uuid.UUID) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	if !p.MaintenanceEnabled {
		return s.limitError(ctx, db, LimitMaintenance, 0, 0, p)
	}
	return nil
}

// CanUseTCP returns a *LimitError when the plan does not include TCP port monitors. It guards creating one and turning one back on;
// listing, pausing and deleting stay available after a downgrade.
func (s *Service) CanUseTCP(ctx context.Context, db DB, orgID uuid.UUID) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	if !p.TCPEnabled {
		return s.limitError(ctx, db, LimitTCP, 0, 0, p)
	}
	return nil
}

// CanUseOTLPExport returns a *LimitError when the plan does not include OTLP export. It guards saving and testing the setting; after a downgrade
// the worker stops queuing spans by itself (OTLPExportEnabledSQL), and the setting is kept for an upgrade.
func (s *Service) CanUseOTLPExport(ctx context.Context, db DB, orgID uuid.UUID) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	if !p.OTLPExportEnabled {
		return s.limitError(ctx, db, LimitOTLPExport, 0, 0, p)
	}
	return nil
}

// CanUseAIDrafts returns a *LimitError when the plan does not include AI-drafted incident updates. It guards turning them on and every draft, so a
// downgrade stops them at once.
func (s *Service) CanUseAIDrafts(ctx context.Context, db DB, orgID uuid.UUID) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	if !p.AIDraftsEnabled {
		return s.limitError(ctx, db, LimitAIDrafts, 0, 0, p)
	}
	return nil
}

// CanUseAIAnalysis returns a *LimitError when the plan includes no AI incident analyses. The monthly allowance is counted by internal/incidentanalysis.
func (s *Service) CanUseAIAnalysis(ctx context.Context, db DB, orgID uuid.UUID) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	if p.MaxAIAnalyses <= 0 {
		return s.limitError(ctx, db, LimitAIAnalyses, 0, 0, p)
	}
	return nil
}

// AIAnalysisLimitError is the error for an organization whose month's analyses are used up.
func (s *Service) AIAnalysisLimitError(ctx context.Context, db DB, p Plan, used int) error {
	return s.limitError(ctx, db, LimitAIAnalyses, p.MaxAIAnalyses, used, p)
}

// CanGenerateReports returns a *LimitError when the plan does not include PDF reports. It guards downloading a report and turning on the monthly email;
// the monthly job also stops sending for an organization that has since been downgraded.
func (s *Service) CanGenerateReports(ctx context.Context, db DB, orgID uuid.UUID) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	if !p.ReportsEnabled {
		return s.limitError(ctx, db, LimitReports, 0, 0, p)
	}
	return nil
}

// CanUseBrandedReports returns a *LimitError when the plan does not let reports carry the organization's own name and logo. It guards changing the
// branding; a stored logo is kept after a downgrade but no longer printed, so reports simply go back to the HawkEye look.
func (s *Service) CanUseBrandedReports(ctx context.Context, db DB, orgID uuid.UUID) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	if !p.BrandedReportsEnabled {
		return s.limitError(ctx, db, LimitBrandedReports, 0, 0, p)
	}
	return nil
}

// CheckRegions returns a *LimitError when a monitor asks for more regions than the plan allows.
func (s *Service) CheckRegions(ctx context.Context, db DB, orgID uuid.UUID, count int) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	if count > p.MaxRegions {
		return s.limitError(ctx, db, LimitRegions, p.MaxRegions, count, p)
	}
	return nil
}

// CanAddDomain returns a *LimitError when the organization already tracks as many domains as its plan includes. It guards adding a domain by hand
// only: domains that come from monitors are always recorded, and those beyond the limit are simply not looked up until the plan allows them.
// To be safe under concurrency, call it in a transaction that holds the organization row lock.
func (s *Service) CanAddDomain(ctx context.Context, db DB, orgID uuid.UUID) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	var used int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM domains WHERE organization_id = $1`, orgID).Scan(&used); err != nil {
		return err
	}
	if used >= p.MaxDomains {
		return s.limitError(ctx, db, LimitDomains, p.MaxDomains, used, p)
	}
	return nil
}

// CanCreateStatusPage returns a *LimitError when the organization already has as many status pages as its plan includes. Pages kept after a
// downgrade keep working; only adding another is refused. To be safe under concurrency, call it in a transaction that holds the organization row lock.
func (s *Service) CanCreateStatusPage(ctx context.Context, db DB, orgID uuid.UUID) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	var used int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM status_pages WHERE organization_id = $1`, orgID).Scan(&used); err != nil {
		return err
	}
	if used >= p.MaxStatusPages {
		return s.limitError(ctx, db, LimitStatusPages, p.MaxStatusPages, used, p)
	}
	return nil
}

// CanCreateClientLink returns a *LimitError when the organization already has as many client links as its plan includes. Links kept after a
// downgrade keep working; only adding another is refused. Call it in a transaction that holds the organization row lock.
func (s *Service) CanCreateClientLink(ctx context.Context, db DB, orgID uuid.UUID) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	var used int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM client_links WHERE organization_id = $1`, orgID).Scan(&used); err != nil {
		return err
	}
	if used >= p.MaxClientLinks {
		return s.limitError(ctx, db, LimitClientLinks, p.MaxClientLinks, used, p)
	}
	return nil
}

// CanUsePrivateLocations returns a *LimitError when the plan includes no private locations, for a monitor that chooses some. Otherwise it returns
// how many the plan includes, which is the most one monitor can run from.
func (s *Service) CanUsePrivateLocations(ctx context.Context, db DB, orgID uuid.UUID) (int, error) {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return 0, err
	}
	if p.MaxPrivateLocations == 0 {
		return 0, s.limitError(ctx, db, LimitPrivateLocs, 0, 0, p)
	}
	return p.MaxPrivateLocations, nil
}

// CanCreatePrivateLocation returns a *LimitError when the organization already has as many private locations as its plan includes. Call it in
// a transaction that holds the organization row lock.
func (s *Service) CanCreatePrivateLocation(ctx context.Context, db DB, orgID uuid.UUID) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	var used int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM private_locations WHERE organization_id = $1 AND deleted_at IS NULL`, orgID).Scan(&used); err != nil {
		return err
	}
	if used >= p.MaxPrivateLocations {
		return s.limitError(ctx, db, LimitPrivateLocs, p.MaxPrivateLocations, used, p)
	}
	return nil
}

// CanAddStatusPageDomain returns a *LimitError when the plan has no room for another custom domain. exceptPage is the page the domain is for: a
// domain it already has is about to be replaced, so it does not count. Domains kept after a downgrade keep their state (the serving side decides
// what is shown); this only guards claiming a new one.
func (s *Service) CanAddStatusPageDomain(ctx context.Context, db DB, orgID, exceptPage uuid.UUID) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	var used int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM status_page_domains WHERE organization_id = $1 AND page_id <> $2`, orgID, exceptPage).Scan(&used); err != nil {
		return err
	}
	if used >= p.MaxStatusPageDomains {
		return s.limitError(ctx, db, LimitPageDomains, p.MaxStatusPageDomains, used, p)
	}
	return nil
}

// CanBrandStatusPages returns a *LimitError when the plan does not include a logo, accent color and website link on status pages.
func (s *Service) CanBrandStatusPages(ctx context.Context, db DB, orgID uuid.UUID) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	if !p.StatusPageBranding {
		return s.limitError(ctx, db, LimitPageBranding, 0, 0, p)
	}
	return nil
}

// CanWhiteLabelStatusPages returns a *LimitError when the plan does not include hiding "Powered by HawkEye" on status pages.
func (s *Service) CanWhiteLabelStatusPages(ctx context.Context, db DB, orgID uuid.UUID) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	if !p.StatusPageWhiteLabel {
		return s.limitError(ctx, db, LimitWhiteLabel, 0, 0, p)
	}
	return nil
}

// CanWriteViaAPI returns a *LimitError when the plan does not let API keys change data. It guards every write made with a key, so a key stops making
// changes after a downgrade (and works again after an upgrade). Reading, and creating monitors (within the plan's limits), are open to keys on every
// plan, so the API and MCP routes that create monitors don't call it; read and write keys can therefore be made on every plan.
func (s *Service) CanWriteViaAPI(ctx context.Context, db DB, orgID uuid.UUID) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	if !p.APIWriteEnabled {
		return s.limitError(ctx, db, LimitAPIWrite, 0, 0, p)
	}
	return nil
}

func countMonitors(ctx context.Context, db DB, orgID uuid.UUID) (n int, err error) {
	err = db.QueryRow(ctx, `SELECT count(*) FROM monitors WHERE organization_id = $1 AND deleted_at IS NULL`, orgID).Scan(&n)
	return n, err
}

// CanCreateWorkflow returns a *LimitError when the plan has no room for another multi-step API check (it also needs room for a monitor:
// CanCreateMonitor). Call it in the transaction that holds the organization row lock, like CanCreateMonitor.
func (s *Service) CanCreateWorkflow(ctx context.Context, db DB, orgID uuid.UUID) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	var used int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM monitors WHERE organization_id = $1 AND kind = 'workflow' AND deleted_at IS NULL`, orgID).Scan(&used); err != nil {
		return err
	}
	if used >= p.MaxWorkflows {
		return s.limitError(ctx, db, LimitWorkflows, p.MaxWorkflows, used, p)
	}
	return nil
}

// CheckWorkflowSteps returns a *LimitError when a multi-step API check has more steps than the plan allows.
func (s *Service) CheckWorkflowSteps(ctx context.Context, db DB, orgID uuid.UUID, steps int) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	if steps > p.MaxWorkflowSteps {
		return s.limitError(ctx, db, LimitWorkflowSteps, p.MaxWorkflowSteps, steps, p)
	}
	return nil
}

// CanCreateMonitor returns a *LimitError when the organization has no monitor capacity left.
// An organization above its limit (after a downgrade) keeps its monitors but cannot add more.
// To be safe under concurrency, call it in a transaction that holds the organization row lock.
func (s *Service) CanCreateMonitor(ctx context.Context, db DB, orgID uuid.UUID) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	used, err := countMonitors(ctx, db, orgID)
	if err != nil {
		return err
	}
	if used >= p.MaxMonitors {
		return s.limitError(ctx, db, LimitMonitors, p.MaxMonitors, used, p)
	}
	return nil
}

// CheckInterval returns a *LimitError when seconds is below the plan minimum.
func (s *Service) CheckInterval(ctx context.Context, db DB, orgID uuid.UUID, seconds int) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	if seconds < p.MinimumCheckIntervalSeconds {
		return s.limitError(ctx, db, LimitCheckInterval, p.MinimumCheckIntervalSeconds, seconds, p)
	}
	return nil
}

// CanAddTeamMember checks that one more person may join now: only people who have already joined count.
func (s *Service) CanAddTeamMember(ctx context.Context, db DB, orgID uuid.UUID) error {
	return s.checkSeats(ctx, db, orgID, false)
}

// CanInviteTeamMember checks that one more invitation may be sent. A pending invitation holds a seat, so an owner cannot send more invitations
// than there are seats and then find that the last people to accept are turned away.
func (s *Service) CanInviteTeamMember(ctx context.Context, db DB, orgID uuid.UUID) error {
	return s.checkSeats(ctx, db, orgID, true)
}

func (s *Service) checkSeats(ctx context.Context, db DB, orgID uuid.UUID, countInvitations bool) error {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	var used int
	if err := db.QueryRow(ctx, `SELECT (SELECT count(*) FROM organization_members WHERE organization_id = $1)
		+ CASE WHEN $2 THEN (SELECT count(*) FROM organization_invitations WHERE organization_id = $1 AND expires_at > now()) ELSE 0 END`,
		orgID, countInvitations).Scan(&used); err != nil {
		return err
	}
	if used >= p.MaxTeamMembers {
		return s.limitError(ctx, db, LimitTeamMembers, p.MaxTeamMembers, used, p)
	}
	return nil
}

// Usage summarizes consumption against the plan for the UI.
type Usage struct {
	Plan         Plan  `json:"plan"`
	MonitorsUsed int   `json:"monitors_used"`
	MonitorLimit int   `json:"monitor_limit"`
	OverLimit    bool  `json:"over_limit"`
	NextPlan     *Plan `json:"next_plan"`
	// ChecksPerMinute is what the running monitors make together, counting each location; its limit is null when the plan has none.
	ChecksPerMinute      int  `json:"checks_per_minute"`
	ChecksPerMinuteLimit *int `json:"checks_per_minute_limit"`
}

func (s *Service) Usage(ctx context.Context, db DB, orgID uuid.UUID) (Usage, error) {
	p, err := EffectivePlan(ctx, db, orgID)
	if err != nil {
		return Usage{}, err
	}
	used, err := countMonitors(ctx, db, orgID)
	if err != nil {
		return Usage{}, err
	}
	next, err := nextPlan(ctx, db, p)
	if err != nil {
		return Usage{}, err
	}
	rate, err := ChecksPerMinute(ctx, db, orgID, p)
	if err != nil {
		return Usage{}, err
	}
	return Usage{Plan: p, MonitorsUsed: used, MonitorLimit: p.MaxMonitors, OverLimit: used > p.MaxMonitors, NextPlan: next,
		ChecksPerMinute: rate, ChecksPerMinuteLimit: p.MaxChecksPerMinute}, nil
}
