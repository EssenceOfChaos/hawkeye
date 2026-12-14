-- Imports from other monitoring services (docs/plan-uptimerobot-import.md). A row is one account read: its preview (no credentials), the
-- credentials to move (sealed, cleared on apply), and the result. Retention clears the details a day after the preview expires and keeps the
-- row, with its gap counts (reason codes and numbers only), for 13 months.
CREATE TABLE imports (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id    uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    created_by         uuid REFERENCES users (id) ON DELETE SET NULL,
    source             text NOT NULL,
    preview            jsonb,
    secrets            text,
    created_at         timestamptz NOT NULL DEFAULT now(),
    expires_at         timestamptz NOT NULL,
    applied_at         timestamptz,
    result             jsonb,
    gaps               jsonb NOT NULL DEFAULT '{}',
    details_cleared_at timestamptz
);
CREATE INDEX imports_organization_created ON imports (organization_id, created_at DESC);
CREATE INDEX imports_created ON imports (created_at);

-- Where an object came from, so applying an import twice (or two imports of one account) never makes it twice.
ALTER TABLE monitors ADD COLUMN import_source text, ADD COLUMN import_source_id text;
ALTER TABLE notification_settings ADD COLUMN import_source text, ADD COLUMN import_source_id text;
ALTER TABLE maintenance_windows ADD COLUMN import_source text, ADD COLUMN import_source_id text;
ALTER TABLE status_pages ADD COLUMN import_source text, ADD COLUMN import_source_id text;

-- A deleted monitor can be imported again.
CREATE UNIQUE INDEX monitors_import_source ON monitors (organization_id, import_source, import_source_id)
    WHERE import_source_id IS NOT NULL AND deleted_at IS NULL;
CREATE UNIQUE INDEX notification_settings_import_source ON notification_settings (organization_id, import_source, import_source_id)
    WHERE import_source_id IS NOT NULL;
CREATE UNIQUE INDEX maintenance_windows_import_source ON maintenance_windows (organization_id, import_source, import_source_id)
    WHERE import_source_id IS NOT NULL;
CREATE UNIQUE INDEX status_pages_import_source ON status_pages (organization_id, import_source, import_source_id)
    WHERE import_source_id IS NOT NULL;
