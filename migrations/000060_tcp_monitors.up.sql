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
