-- Private locations (docs/plan-private-locations.md): agents customers run inside their own networks, which claim check jobs for their location
-- over the agent API and report the results. Additive only: regional workers claim their own region code and never see a location's jobs, whose
-- region is 'pl:<location id>'.

ALTER TABLE plans ADD COLUMN max_private_locations int NOT NULL DEFAULT 0;
UPDATE plans SET max_private_locations = 1 WHERE code = 'pro';
UPDATE plans SET max_private_locations = 5 WHERE code = 'agency';

CREATE TABLE private_locations (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name            text        NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
    created_by      uuid        REFERENCES users(id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    deleted_at      timestamptz,
    -- What the agent last reported about itself (it is the customer's machine: shown, never trusted for anything else).
    last_seen_at    timestamptz,
    agent_version   text,
    agent_hostname  text,
    agent_addr      text,
    capabilities    text[]      NOT NULL DEFAULT '{}',
    -- Set and cleared by the offline sweeper (step 3).
    offline_since   timestamptz
);
CREATE INDEX private_locations_org_idx ON private_locations (organization_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX private_locations_name_idx ON private_locations (organization_id, lower(name)) WHERE deleted_at IS NULL;

-- Agent keys ("hka_…"): only a SHA-256 hash is stored, as for API keys. A location can have two live keys at once, so a key can be rotated
-- without stopping the agent. They don't expire unless the owner sets a date (docs/plan-private-locations.md, "Agent key defaults").
CREATE TABLE private_location_keys (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    location_id  uuid        NOT NULL REFERENCES private_locations(id) ON DELETE CASCADE,
    key_hash     bytea       NOT NULL UNIQUE,
    prefix       text        NOT NULL,
    created_by   uuid        REFERENCES users(id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz,
    revoked_at   timestamptz,
    last_used_at timestamptz
);
CREATE INDEX private_location_keys_location_idx ON private_location_keys (location_id);

-- The private locations a monitor runs from. A monitor uses either these or public regions (monitors.regions), never both.
ALTER TABLE monitors ADD COLUMN private_location_ids uuid[] NOT NULL DEFAULT '{}';
