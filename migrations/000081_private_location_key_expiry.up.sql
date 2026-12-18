-- Expiry emails for private location agent keys (docs/plan-private-locations.md, "Agent key defaults"), as for API keys
-- (000033): when the "expires in 7 days" and "has expired" emails went out, so each is sent once. Additive.
ALTER TABLE private_location_keys ADD COLUMN expiry_warned_at timestamptz;
ALTER TABLE private_location_keys ADD COLUMN expired_notified_at timestamptz;
