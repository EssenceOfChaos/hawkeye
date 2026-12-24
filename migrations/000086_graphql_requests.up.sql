-- GraphQL requests (docs/plan-graphql.md). body_format says how the body was written: as text, or as a GraphQL request built from a query
-- and variables. graphql_operation is what the server worked out when the monitor was saved: a query only reads, so it runs like a GET.
ALTER TABLE monitors
    ADD COLUMN body_format text NOT NULL DEFAULT 'text' CHECK (body_format IN ('text', 'graphql')),
    ADD COLUMN graphql_operation text CHECK (graphql_operation IN ('query', 'mutation')),
    ADD CONSTRAINT monitors_graphql_operation_format CHECK ((body_format = 'graphql') = (graphql_operation IS NOT NULL));

ALTER TABLE monitor_steps
    ADD COLUMN body_format text NOT NULL DEFAULT 'text' CHECK (body_format IN ('text', 'graphql')),
    ADD COLUMN graphql_operation text CHECK (graphql_operation IN ('query', 'mutation')),
    ADD CONSTRAINT monitor_steps_graphql_operation_format CHECK ((body_format = 'graphql') = (graphql_operation IS NOT NULL));
