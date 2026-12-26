-- Pro includes 3 people instead of 1 (docs/plan-checkly-import.md, "Pro seats"): a small team moving from a service that includes a few seats
-- no longer needs Agency only to invite them.
UPDATE plans SET max_team_members = 3 WHERE code = 'pro';
