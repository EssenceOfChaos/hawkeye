-- DNS change alerts learn a CDN's rotating addresses (docs/plan-dns-rotation.md). Existing locations keep learn_until NULL: they have history
-- already. The regional workers' older code leaves these columns alone, so it works with this schema for the moment before it is replaced.
ALTER TABLE dns_baselines
    ADD COLUMN learn_until timestamptz,
    ADD COLUMN new_sets timestamptz[] NOT NULL DEFAULT '{}',
    ADD COLUMN rotating boolean NOT NULL DEFAULT false;
