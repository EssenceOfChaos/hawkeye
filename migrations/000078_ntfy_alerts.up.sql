-- ntfy alert destinations (docs/plan-ntfy.md). `destination` is the sealed topic URL, with an optional access token in its query (moved into an
-- Authorization header at send time), like the other URL channels. Only the new API creates ntfy rows, so the release before this one never reads one.
ALTER TABLE notification_settings DROP CONSTRAINT notification_settings_channel_check;
ALTER TABLE notification_settings ADD CONSTRAINT notification_settings_channel_check
    CHECK (channel IN ('email', 'webhook', 'slack', 'discord', 'teams', 'telegram', 'pagerduty', 'ntfy'));
