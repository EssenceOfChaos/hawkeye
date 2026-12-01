-- Refuse rather than delete: a customer's TCP monitors and their history are never dropped by a rollback.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM monitors WHERE kind = 'tcp') THEN
        RAISE EXCEPTION 'cannot roll back 000060: TCP monitors exist; delete them first (this migration never deletes monitors)';
    END IF;
END $$;

ALTER TABLE incidents DROP COLUMN stopped_reason;
DROP INDEX monitors_tcp_org_idx;
ALTER TABLE plans DROP COLUMN tcp_enabled;
ALTER TABLE monitors
    DROP CONSTRAINT monitors_tcp_fields,
    DROP COLUMN plan_paused,
    DROP COLUMN tcp_port,
    DROP CONSTRAINT monitors_kind_check,
    ADD CONSTRAINT monitors_kind_check CHECK (kind IN ('http', 'heartbeat', 'dns', 'workflow'));
