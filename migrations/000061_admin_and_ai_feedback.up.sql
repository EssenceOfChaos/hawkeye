-- The staff page and feedback on AI analyses (docs/plan-admin-and-ai-feedback.md).

-- The exact facts a finished analysis sent to the model. They are rebuilt from the snapshot and the monitor's current settings when a run starts,
-- so a later edit to the monitor would change them: a "not helpful" vote copies them from here.
ALTER TABLE incident_analyses ADD COLUMN facts jsonb;

-- One vote per person per analysis run. A "not helpful" vote's reason and note are optional. A run is identified by its incident and requested_at (asking again replaces the analysis and starts with no
-- votes). Each vote keeps its own copy of what it judged, because a re-run overwrites the analysis. It outlives its incident, so the staff page's
-- counts keep their history; it goes with its organization or its voter's account, and retention removes it after 365 days.
CREATE TABLE ai_analysis_feedback (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    incident_id     uuid REFERENCES incidents (id) ON DELETE SET NULL,
    organization_id uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    user_id         uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    requested_at    timestamptz NOT NULL,
    helpful         boolean NOT NULL,
    reason          text CHECK (reason IN ('wrong_cause', 'too_vague', 'nothing_new', 'other')),
    note            text CHECK (char_length(note) <= 280),
    category        text,
    confidence      text,
    likely_cause    text,
    evidence        jsonb,
    next_step       text,
    model           text,
    -- Only for "not helpful": the facts the analysis was given, exactly as sent.
    facts           jsonb,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (incident_id, requested_at, user_id),
    CHECK (NOT helpful OR (reason IS NULL AND note IS NULL AND facts IS NULL))
);
CREATE INDEX ai_analysis_feedback_created_idx ON ai_analysis_feedback (created_at);
CREATE INDEX ai_analysis_feedback_org_idx ON ai_analysis_feedback (organization_id);
CREATE INDEX ai_analysis_feedback_user_idx ON ai_analysis_feedback (user_id);

-- A feature's launch announced from the staff page: recorded once, then a job emails each confirmed sign-up and deletes it.
CREATE TABLE waitlist_announcements (
    feature      text PRIMARY KEY,
    announced_at timestamptz NOT NULL DEFAULT now(),
    announced_by uuid REFERENCES users (id) ON DELETE SET NULL,
    recipients   integer NOT NULL DEFAULT 0,
    sent         integer NOT NULL DEFAULT 0,
    failed       integer NOT NULL DEFAULT 0,
    finished_at  timestamptz
);

-- The announcement email's attempts, and when the next one is due (NULL: not being announced).
ALTER TABLE waitlist_entries
    ADD COLUMN announce_attempts smallint NOT NULL DEFAULT 0,
    ADD COLUMN announce_after    timestamptz;
CREATE INDEX waitlist_entries_announce_idx ON waitlist_entries (announce_after) WHERE announce_after IS NOT NULL;
