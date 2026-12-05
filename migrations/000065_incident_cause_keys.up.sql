-- What an outage might share with the organization's other outages (docs/plan-shared-cause-grouping.md): its server, network, domain, CDN or
-- host and that provider's answer, and how it failed, as short keys such as 'ip:203.0.113.7'. Worked out once, from the failure snapshot and the
-- location's last good response, when the outage is confirmed (incidents.CauseKeys). Alerts and the incident page compare them to say what failing
-- monitors have in common.
--
-- organization_id and started_at are the incident's, copied so that finding related outages never leaves the organization and uses one index.
CREATE TABLE incident_cause_keys (
    incident_id     uuid NOT NULL REFERENCES incidents (id) ON DELETE CASCADE,
    organization_id uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    started_at      timestamptz NOT NULL,
    key             text NOT NULL CHECK (char_length(key) BETWEEN 3 AND 300),
    PRIMARY KEY (incident_id, key)
);
CREATE INDEX incident_cause_keys_lookup ON incident_cause_keys (organization_id, key, started_at);
