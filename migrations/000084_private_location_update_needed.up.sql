-- "Update needed" for private location agents below the minimum version (docs/plan-private-locations.md, "Versions"): when a too-old agent
-- last called in (its calls no longer count as contact, so the location goes offline once instead of flapping), and when the owner was emailed
-- about it, so the email goes once. Both clear when a supported agent calls in. Additive.
ALTER TABLE private_locations ADD COLUMN update_needed_since timestamptz;
ALTER TABLE private_locations ADD COLUMN update_notified_at timestamptz;
