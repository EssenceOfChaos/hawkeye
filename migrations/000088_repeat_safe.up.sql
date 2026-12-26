-- The customer says a monitor's request, which may change data (POST, PUT, PATCH, DELETE or a GraphQL mutation), is safe to repeat every
-- minute, so it may run faster than the usual 5 minutes. Off unless they say so.
ALTER TABLE monitors ADD COLUMN repeat_safe boolean NOT NULL DEFAULT false;
