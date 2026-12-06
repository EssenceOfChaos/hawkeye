-- Client view-only links (docs/plan-client-links.md): a private address per client (one tag) that shows that tag's monitors, uptime, incidents
-- and monthly reports with no login. Only a SHA-256 hash of the secret is stored, as for API keys, so a database leak holds no working links;
-- the address is shown once, when it is made or replaced. Deleting the tag ends the link.
CREATE TABLE client_links (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    tag_id          uuid NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    name            text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),      -- the client's name, the page's title
    token_hash      bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    token_hint      text NOT NULL CHECK (char_length(token_hint) BETWEEN 1 AND 8),  -- the first characters, to tell links apart
    show_causes     boolean NOT NULL DEFAULT false,                                 -- the kind of failure on incidents
    show_reports    boolean NOT NULL DEFAULT true,                                  -- monthly PDF reports, on plans with reports
    expires_at      timestamptz,                                                    -- NULL: until revoked
    created_by      uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    replaced_at     timestamptz,                                                    -- when the address was last replaced
    last_viewed_at  timestamptz                                                     -- written at most once an hour
);
CREATE INDEX client_links_org_idx ON client_links (organization_id, created_at);
CREATE INDEX client_links_tag_idx ON client_links (tag_id);

-- How many links each plan includes: Pro 3 and Agency 50, the same as status pages; none on Free.
ALTER TABLE plans ADD COLUMN max_client_links integer NOT NULL DEFAULT 0 CHECK (max_client_links >= 0);
UPDATE plans SET max_client_links = 3 WHERE code = 'pro';
UPDATE plans SET max_client_links = 50 WHERE code = 'agency';
