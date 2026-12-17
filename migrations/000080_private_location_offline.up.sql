-- Private locations, step 3 (docs/plan-private-locations.md, "Offline handling"): when a location's agent stops calling in, and the alerts
-- that says so. Additive for the release before it: older code never writes the new columns or event types.

-- One row per time a location's agent went silent (last_seen_at older than 90 seconds) until it called in again. started_at is the agent's
-- last contact, ended_at its first contact afterward. The open row (ended_at NULL) mirrors private_locations.offline_since.
CREATE TABLE private_location_outages (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    location_id uuid        NOT NULL REFERENCES private_locations (id) ON DELETE CASCADE,
    started_at  timestamptz NOT NULL,
    ended_at    timestamptz,
    CONSTRAINT private_location_outages_ended_after_start CHECK (ended_at IS NULL OR ended_at >= started_at)
);
CREATE UNIQUE INDEX private_location_outages_one_open ON private_location_outages (location_id) WHERE ended_at IS NULL;
CREATE INDEX private_location_outages_location_idx ON private_location_outages (location_id, started_at DESC);

-- A location beyond the organization's plan (after a downgrade, the newest ones first): the scheduler queues nothing for it, its agent is
-- refused, and monitors that run only there are plan-paused. Kept by the scheduler, as monitors.plan_paused is.
ALTER TABLE private_locations ADD COLUMN over_plan boolean NOT NULL DEFAULT false;

-- A monitor that runs from private locations, none of which is online: its checks can't run, so its status is "location offline" in the app
-- rather than whatever it last was. Kept by the offline sweeper.
ALTER TABLE monitors ADD COLUMN locations_offline boolean NOT NULL DEFAULT false;
CREATE INDEX monitors_private_locations_idx ON monitors (organization_id) WHERE cardinality(private_location_ids) > 0 AND deleted_at IS NULL;

-- The alerts: "location offline" when an outage opens, "location online" when it ends.
ALTER TABLE notification_deliveries ADD COLUMN location_outage_id uuid REFERENCES private_location_outages (id) ON DELETE CASCADE;
ALTER TABLE notification_deliveries DROP CONSTRAINT notification_deliveries_event_type_check;
ALTER TABLE notification_deliveries ADD CONSTRAINT notification_deliveries_event_type_check
    CHECK (event_type IN ('outage', 'recovery', 'ssl_expiry', 'domain_expiry', 'slow', 'slow_recovery', 'dns_change', 'dns_change_closed',
        'flapping', 'flapping_ended', 'location_offline', 'location_online'));
ALTER TABLE notification_deliveries DROP CONSTRAINT notification_deliveries_shape;
ALTER TABLE notification_deliveries ADD CONSTRAINT notification_deliveries_shape CHECK (
    (event_type = 'ssl_expiry' AND incident_id IS NULL AND monitor_id IS NOT NULL AND ssl_expires_at IS NOT NULL AND ssl_bucket IS NOT NULL
        AND domain_id IS NULL AND slowdown_id IS NULL AND dns_change_id IS NULL AND flap_episode_id IS NULL AND location_outage_id IS NULL)
    OR (event_type = 'domain_expiry' AND incident_id IS NULL AND monitor_id IS NULL AND domain_id IS NOT NULL
        AND domain_expires_at IS NOT NULL AND domain_bucket IS NOT NULL AND slowdown_id IS NULL AND dns_change_id IS NULL AND flap_episode_id IS NULL
        AND location_outage_id IS NULL)
    OR (event_type IN ('outage', 'recovery') AND incident_id IS NOT NULL AND domain_id IS NULL AND slowdown_id IS NULL AND dns_change_id IS NULL
        AND flap_episode_id IS NULL AND location_outage_id IS NULL)
    OR (event_type IN ('slow', 'slow_recovery') AND slowdown_id IS NOT NULL AND incident_id IS NULL AND monitor_id IS NULL AND domain_id IS NULL
        AND dns_change_id IS NULL AND flap_episode_id IS NULL AND location_outage_id IS NULL)
    OR (event_type IN ('dns_change', 'dns_change_closed') AND dns_change_id IS NOT NULL AND incident_id IS NULL AND monitor_id IS NULL
        AND domain_id IS NULL AND slowdown_id IS NULL AND flap_episode_id IS NULL AND location_outage_id IS NULL)
    OR (event_type IN ('flapping', 'flapping_ended') AND flap_episode_id IS NOT NULL AND incident_id IS NULL AND monitor_id IS NULL
        AND domain_id IS NULL AND slowdown_id IS NULL AND dns_change_id IS NULL AND location_outage_id IS NULL)
    OR (event_type IN ('location_offline', 'location_online') AND location_outage_id IS NOT NULL AND incident_id IS NULL AND monitor_id IS NULL
        AND domain_id IS NULL AND slowdown_id IS NULL AND dns_change_id IS NULL AND flap_episode_id IS NULL));
-- One alert per outage, recipient and event.
CREATE UNIQUE INDEX notification_deliveries_location_idem
    ON notification_deliveries (location_outage_id, notification_setting_id, event_type) WHERE location_outage_id IS NOT NULL;
