-- The Enterprise plan, not on sale yet: active = false keeps it off the price list, out of checkout and away from upgrade advice. Its announced
-- limits are in place; the others are Agency's until it opens, and so is having no limit on checks a minute (it needs one before it is sold:
-- TestAPlanOnSaleWithFastChecksLimitsThem). The price is a placeholder.

-- How many days a monitor's individual results are kept. NULL: as long as the plan's history. Hourly totals, and so uptime, charts and
-- reports, always cover the whole history.
ALTER TABLE plans ADD COLUMN individual_results_days integer CHECK (individual_results_days > 0);

INSERT INTO plans (code, name, active, monthly_price_cents, max_monitors, minimum_check_interval_seconds, history_retention_days, individual_results_days,
    max_ai_analyses, max_private_locations, max_regions,
    max_team_members, reports_enabled, branded_reports_enabled, maintenance_enabled, max_domains, max_status_pages, max_status_page_domains,
    status_page_branding, status_page_white_label, api_write_enabled, max_workflows, max_workflow_steps, ai_drafts_enabled, tcp_enabled,
    max_client_links, otlp_export_enabled)
SELECT 'enterprise', 'Enterprise', false, 0, 1000, 15, 730, 30,
    5000, 15, 8,
    max_team_members, reports_enabled, branded_reports_enabled, maintenance_enabled, max_domains, max_status_pages, max_status_page_domains,
    status_page_branding, status_page_white_label, api_write_enabled, max_workflows, max_workflow_steps, ai_drafts_enabled, tcp_enabled,
    max_client_links, otlp_export_enabled
FROM plans WHERE code = 'agency';

-- Limits raised for one account (plans.OwnLimits lists which can be), set on the staff page. A row counts only while the account is on the plan
-- it was given on, so moving to a cheaper plan doesn't take a raised limit along.
CREATE TABLE account_limits (
    organization_id uuid        NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    plan_id         uuid        NOT NULL REFERENCES plans (id) ON DELETE CASCADE,
    name            text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 50),
    value           integer     NOT NULL CHECK (value > 0),
    set_at          timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, plan_id, name)
);

-- It replaces subscriptions.max_checks_per_minute, which the release before this one still reads. A later migration drops that column.
INSERT INTO account_limits (organization_id, plan_id, name, value)
SELECT organization_id, plan_id, 'max_checks_per_minute', max_checks_per_minute FROM subscriptions WHERE max_checks_per_minute IS NOT NULL;
