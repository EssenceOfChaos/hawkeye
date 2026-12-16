-- OTLP export (docs/plan-tracing.md, step 3): each traced check's own spans sent to the organization's OTLP/HTTP endpoint. Pro and Agency.
ALTER TABLE plans ADD COLUMN otlp_export_enabled boolean NOT NULL DEFAULT false;
UPDATE plans SET otlp_export_enabled = true WHERE code IN ('pro', 'agency');

-- One endpoint per organization, set by the owner. headers is a JSON array of {name, value} with each value sealed (secrets.Box, the
-- organization's id as context); values are never returned.
CREATE TABLE otlp_exports (
    organization_id uuid PRIMARY KEY REFERENCES organizations (id) ON DELETE CASCADE,
    endpoint        text NOT NULL,
    headers         jsonb NOT NULL DEFAULT '[]',
    enabled         boolean NOT NULL DEFAULT true,
    last_success_at timestamptz,
    last_error      text,
    last_error_at   timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

-- Spans waiting to be sent: one row per check. Workers insert; the export job on the primary claims a batch of one organization's rows with a
-- lease, sends them and deletes them.
CREATE TABLE otlp_span_queue (
    id              bigserial PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    spans           jsonb NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    attempts        smallint NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    locked_until    timestamptz
);
CREATE INDEX otlp_span_queue_org_idx ON otlp_span_queue (organization_id, id);
CREATE INDEX otlp_span_queue_due_idx ON otlp_span_queue (next_attempt_at);
