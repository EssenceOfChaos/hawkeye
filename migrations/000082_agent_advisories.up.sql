-- Security notices about the private location agent (docs/plan-private-locations.md), sent from the staff page to the owners of every
-- organization with an agent older than the fixed version (the Terms' "Agent software" promise to notify affected customers). Additive.
CREATE TABLE agent_advisories (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    title         text        NOT NULL CHECK (char_length(title) BETWEEN 1 AND 100),
    details       text        NOT NULL CHECK (char_length(details) BETWEEN 1 AND 2000),
    fixed_version text        NOT NULL CHECK (fixed_version ~ '^[0-9]{1,6}\.[0-9]{1,6}(\.[0-9]{1,6})?$'),
    sent_by       uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    recipients    integer     NOT NULL DEFAULT 0,
    sent          integer     NOT NULL DEFAULT 0,
    failed        integer     NOT NULL DEFAULT 0,
    finished_at   timestamptz
);

-- One row per email still to send (an organization's owner), deleted once it is sent or given up on. Claimed with a lease (send_after).
CREATE TABLE agent_advisory_recipients (
    advisory_id     uuid        NOT NULL REFERENCES agent_advisories (id) ON DELETE CASCADE,
    organization_id uuid        NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    send_after      timestamptz NOT NULL DEFAULT now(),
    attempts        smallint    NOT NULL DEFAULT 0,
    PRIMARY KEY (advisory_id, organization_id, user_id)
);
CREATE INDEX agent_advisory_recipients_due_idx ON agent_advisory_recipients (send_after);
