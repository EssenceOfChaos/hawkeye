-- Shareable milestones (docs/plan-share-milestones.md): moments worth sharing, such as an organization's first monitor or 30 days of monitoring.
-- A worker job records each one when the organization reaches it; the app shows each member a one-time card to share it on X or Telegram.

-- Each person can turn the cards off (Account → Sharing). On by default.
ALTER TABLE users ADD COLUMN share_prompts_off_at timestamptz;

-- Reached at most once per organization. detail holds what the post says: the uptime figure and check count, or the incident and its length.
CREATE TABLE milestones (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid        NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    kind            text        NOT NULL CHECK (kind IN ('first_monitor', 'days_30', 'days_100', 'uptime', 'first_incident_resolved')),
    reached_at      timestamptz NOT NULL DEFAULT now(),
    detail          jsonb       NOT NULL DEFAULT '{}',
    UNIQUE (organization_id, kind)
);

-- Who has been shown a milestone's card, and what they did with it (null while they have only seen it).
CREATE TABLE milestone_views (
    milestone_id uuid        NOT NULL REFERENCES milestones (id) ON DELETE CASCADE,
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    shown_at     timestamptz NOT NULL DEFAULT now(),
    action       text        CHECK (action IN ('shared_x', 'shared_telegram', 'dismissed')),
    PRIMARY KEY (milestone_id, user_id)
);
-- "Shown a card in the last week?", asked before showing another.
CREATE INDEX milestone_views_user_shown_idx ON milestone_views (user_id, shown_at DESC);

-- Milestones organizations reached before this release are recorded as already seen by their current members, so nobody gets cards about the past.
-- The uptime milestone is left to the job: it describes the last 30 days, so it is current whenever it is found.
INSERT INTO milestones (organization_id, kind, reached_at)
SELECT organization_id, 'first_monitor', min(created_at) FROM monitors GROUP BY organization_id;

INSERT INTO milestones (organization_id, kind, reached_at)
SELECT organization_id, d.kind, min(created_at) + d.days * interval '1 day'
FROM monitors, (VALUES ('days_30', 30), ('days_100', 100)) AS d (kind, days)
WHERE deleted_at IS NULL
GROUP BY organization_id, d.kind, d.days
HAVING min(created_at) <= now() - d.days * interval '1 day';

INSERT INTO milestones (organization_id, kind, reached_at)
SELECT m.organization_id, 'first_incident_resolved', min(i.resolved_at)
FROM incidents i JOIN monitors m ON m.id = i.monitor_id
WHERE i.status = 'resolved'
GROUP BY m.organization_id;

INSERT INTO milestone_views (milestone_id, user_id)
SELECT ms.id, om.user_id FROM milestones ms JOIN organization_members om ON om.organization_id = ms.organization_id;
