# Recorded Checkly responses

Recorded on 2026-12-26 from a Hobby account with test items made for this, switched off, and deleted afterward. Names, addresses, IDs and tokens are
replaced; every password and secret in them is made up. What they showed is in `docs/plan-checkly-import.md`, *Step 0 findings*.

| File | Request |
|---|---|
| `accounts.json` | `GET /v1/accounts` |
| `account_me.json` | `GET /v1/accounts/me`, only the fields the import reads |
| `checks.json` | `GET /v1/checks?applyGroupSettings=true` |
| `checks_in_group_not_merged.json` | The two checks in the group, without `applyGroupSettings` |
| `check_groups.json`, `variables.json`, `alert_channels.json`, `maintenance_windows.json`, `status_pages.json` | `GET /v1/…` of the same name |
| `error_401.json` | Any request with a wrong key |

`spec/` holds what that account couldn't: written from Checkly's published OpenAPI file and, for alert channel settings, its CLI's source. Paid plan names
and add-ons, a Read Only service key's refusals (403) and a rate limit (429) haven't been seen in a real account either.
