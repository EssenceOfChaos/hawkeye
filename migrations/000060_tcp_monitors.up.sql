-- TCP port monitors (docs/plan-tcp-monitors.md). A monitor of kind 'tcp' connects to a host and port and records whether the connection was
-- accepted. The monitor row's url holds the host; tcp_port holds the port (checked against an allowlist in the application, not here).
ALTER TABLE monitors
    DROP CONSTRAINT monitors_kind_check,
    ADD CONSTRAINT monitors_kind_check CHECK (kind IN ('http', 'heartbeat', 'dns', 'workflow', 'tcp')),
    ADD COLUMN tcp_port integer CHECK (tcp_port BETWEEN 1 AND 65535),
    -- Set by the scheduler when the plan no longer includes the monitor's kind, and cleared when it does again. Separate from enabled so the
    -- customer's own pause is never touched.
    ADD COLUMN plan_paused boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT monitors_tcp_fields CHECK ((kind = 'tcp') = (tcp_port IS NOT NULL));

ALTER TABLE plans ADD COLUMN tcp_enabled boolean NOT NULL DEFAULT false;
UPDATE plans SET tcp_enabled = true WHERE code IN ('pro', 'agency');

-- The scheduler looks for out-of-date plan_paused flags on every tick (internal/scheduler syncPlanPauses); this keeps that to the TCP monitors.
CREATE INDEX monitors_tcp_org_idx ON monitors (organization_id) WHERE kind = 'tcp' AND deleted_at IS NULL;

-- Why HawkEye closed an incident itself rather than a recovery: 'plan' when the scheduler stopped checking the monitor because the plan no longer
-- includes its type. For the team only: status pages never show it.
ALTER TABLE incidents ADD COLUMN stopped_reason text CHECK (stopped_reason IN ('plan'));
