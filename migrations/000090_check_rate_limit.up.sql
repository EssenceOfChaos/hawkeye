-- A limit on how many checks a minute an account's monitors make together, counting each location (docs/plan-fifteen-second-checks.md, "Who
-- gets it"). NULL, as on every plan today, means no such limit. A subscription's own value replaces its plan's, to raise it for one account; it
-- counts only while the plan has a limit.
ALTER TABLE plans ADD COLUMN max_checks_per_minute integer CHECK (max_checks_per_minute > 0);
ALTER TABLE subscriptions ADD COLUMN max_checks_per_minute integer CHECK (max_checks_per_minute > 0);
