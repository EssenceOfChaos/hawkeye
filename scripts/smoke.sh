#!/usr/bin/env bash
# Post-deployment smoke test. Safe to run against production: it only reads, except in --full mode, which registers a throwaway
# account and deletes it again (that sends real emails to the address you give).
#
#   scripts/smoke.sh https://hawkeye.example.org
#   scripts/smoke.sh https://localhost:8443 --insecure                      # self-signed/internal CA (local stacks)
#   scripts/smoke.sh https://hawkeye.example.org --full smoke+$(date +%s)@example.org [--mail-api http://localhost:8026]
set -u
BASE="${1:?usage: smoke.sh BASE_URL [--insecure] [--full EMAIL [--mail-api URL]]}"; shift
BASE="${BASE%/}"
CURL=(curl -sS --max-time 15)
FULL_EMAIL="" ; MAIL_API=""
while [ $# -gt 0 ]; do
  case "$1" in
    --insecure) CURL+=(-k) ;;
    --full) FULL_EMAIL="${2:?--full needs an email address}"; shift ;;
    --mail-api) MAIL_API="${2:?}"; shift ;;
    *) echo "unknown option $1" >&2; exit 2 ;;
  esac; shift
done

pass=0; fail=0
ok()   { printf '  \033[32mPASS\033[0m %s\n' "$1"; pass=$((pass+1)); }
bad()  { printf '  \033[31mFAIL\033[0m %s\n' "$1"; fail=$((fail+1)); }
check() { if eval "$2"; then ok "$1"; else bad "$1"; fi; }
status() { "${CURL[@]}" -o /dev/null -w '%{http_code}' "$@"; }
hdr()    { "${CURL[@]}" -D - -o /dev/null "$1" | tr -d '\r'; }
jq_() { python3 -c "import sys,json; d=json.load(sys.stdin); print($1)"; }

echo "Smoke test against $BASE"
echo "== availability"
check "liveness /healthz is 200"            '[ "$(status "$BASE/healthz")" = 200 ]'
check "readiness /readyz is 200 (database reachable)" '[ "$(status "$BASE/readyz")" = 200 ]'
check "readiness reports the database check"  '"${CURL[@]}" "$BASE/readyz" | grep -q "\"database\":\"ok\""'
check "landing page is served"              '"${CURL[@]}" "$BASE/" | grep -qi "hawkeye"'
check "SPA deep link falls back to the app (/login)" '[ "$(status "$BASE/login")" = 200 ]'
check "the /monitoring campaign page is served as a page, not a 404" '[ "$(status "$BASE/monitoring")" = 200 ]'
check "privacy, terms and contact pages exist" '[ "$(status "$BASE/privacy")" = 200 ] && [ "$(status "$BASE/terms")" = 200 ] && [ "$(status "$BASE/contact")" = 200 ]'
check "each page has its own title and canonical link in the HTML (no JavaScript needed)" '"${CURL[@]}" "$BASE/contact" | grep -q "<title>Contact HawkEye</title>" && "${CURL[@]}" "$BASE/contact" | grep -q "rel=\"canonical\" href=\"https://hawkeye.observer/contact\""'
check "the pricing page is served with its own title and its plans, without JavaScript" '"${CURL[@]}" "$BASE/pricing" | grep -q "<title>Website Monitoring Pricing" && "${CURL[@]}" "$BASE/pricing" | grep -q "Choose your plan"'
check "the free tool pages are served as pages with their own titles" '"${CURL[@]}" "$BASE/tools/uptime-sla-calculator" | grep -q "<title>Uptime Calculator" && "${CURL[@]}" "$BASE/tools/downtime-cost-calculator" | grep -q "<title>Downtime Cost Calculator" && [ "$(status "$BASE/tools")" = 200 ]'
check "the SSL checker page is served and its endpoint needs the CSRF token (403 without it)" '"${CURL[@]}" "$BASE/tools/ssl-certificate-checker" | grep -q "<title>Free SSL Checker" && [ "$(status -X POST -H "Content-Type: application/json" -d "{\"host\":\"example.com\"}" "$BASE/api/v1/tools/ssl-check")" = 403 ]'
check "the cron expression explainer page is served" '"${CURL[@]}" "$BASE/tools/cron-expression-explainer" | grep -q "<title>Cron Expression "'
check "the website audit page is served" '"${CURL[@]}" "$BASE/tools/website-audit" | grep -q "<title>Free Website Audit"'
check "the website security report page is served" '"${CURL[@]}" "$BASE/tools/security-report" | grep -q "<title>Website Security Check"'
check "the website status checker page is served and its endpoint needs the CSRF token (403 without it)" '"${CURL[@]}" "$BASE/tools/is-website-down" | grep -q "<title>Is My Website Down" && [ "$(status -X POST -H "Content-Type: application/json" -d "{\"host\":\"example.com\"}" "$BASE/api/v1/tools/site-check")" = 403 ]'
check "the DNS lookup page is served and its endpoint needs the CSRF token (403 without it)" '"${CURL[@]}" "$BASE/tools/dns-lookup" | grep -q "<title>Free DNS Lookup" && [ "$(status -X POST -H "Content-Type: application/json" -d "{\"host\":\"example.com\"}" "$BASE/api/v1/tools/dns-lookup")" = 403 ]'
check "the CNAME lookup page is served" '"${CURL[@]}" "$BASE/tools/cname-lookup" | grep -q "<title>Free CNAME Lookup"'
check "the TXT record lookup page is served" '"${CURL[@]}" "$BASE/tools/txt-record-lookup" | grep -q "<title>Free TXT Record Lookup"'
check "the domain expiry checker page is served and its endpoint needs the CSRF token (403 without it)" '"${CURL[@]}" "$BASE/tools/domain-expiry-checker" | grep -q "<title>Domain Expiry Checker" && [ "$(status -X POST -H "Content-Type: application/json" -d "{\"host\":\"example.com\"}" "$BASE/api/v1/tools/domain-check")" = 403 ]'
check "the security headers checker page is served and its endpoint needs the CSRF token (403 without it)" '"${CURL[@]}" "$BASE/tools/security-headers-checker" | grep -q "<title>Check Security Headers" && [ "$(status -X POST -H "Content-Type: application/json" -d "{\"host\":\"example.com\"}" "$BASE/api/v1/tools/header-check")" = 403 ]'
check "the email check endpoint needs the CSRF token (403 without it)" '[ "$(status -X POST -H "Content-Type: application/json" -d "{\"host\":\"example.com\"}" "$BASE/api/v1/tools/email-check")" = 403 ]'
check "the /monitoring campaign page asks not to be indexed, in the HTML" '"${CURL[@]}" "$BASE/monitoring" | grep -q "name=\"robots\" content=\"noindex\""'
check "sitemap.xml lists the public pages and no signed-in pages" 's=$("${CURL[@]}" "$BASE/sitemap.xml"); echo "$s" | grep -q "<loc>https://hawkeye.observer/contact</loc>" && ! echo "$s" | grep -qE "hawkeye.observer/(dashboard|login|register|monitoring)<"'
check "the email logo is served as an image" '[ "$(status "$BASE/email/hawkeye-logo.png")" = 200 ] && "${CURL[@]}" -I "$BASE/email/hawkeye-logo.png" | grep -qi "^content-type: image/png"'
check "robots.txt lets crawlers fetch the plans and the contact topics (public pages render from them) and blocks the rest of the API" 'r=$("${CURL[@]}" "$BASE/robots.txt"); echo "$r" | grep -q "^Allow: /api/v1/plans$" && echo "$r" | grep -q "^Allow: /api/v1/contact/categories$" && echo "$r" | grep -q "^Disallow: /api/$"'
check "contact topics are public"            '[ "$("${CURL[@]}" "$BASE/api/v1/contact/categories" | jq_ "len(d[\"categories\"])")" -ge 5 ]'

echo "== API basics"
check "public plan list has three plans"    '[ "$("${CURL[@]}" "$BASE/api/v1/plans" | jq_ "len(d[\"plans\"])")" = 3 ]'
check "unauthenticated /auth/me is 401 with the error envelope" '[ "$(status "$BASE/api/v1/auth/me")" = 401 ] && "${CURL[@]}" "$BASE/api/v1/auth/me" | grep -q UNAUTHENTICATED'
check "CSRF protection is active (login without token is 403)" '[ "$(status -X POST -H "Content-Type: application/json" -d "{}" "$BASE/api/v1/auth/login")" = 403 ]'
check "unknown API route is a JSON 404"     '[ "$(status "$BASE/api/v1/nope")" = 404 ]'
check "the certificate check for customer domains is not reachable from outside" '[ "$(status "$BASE/internal/tls/allow?domain=example.com")" = 404 ] && ! "${CURL[@]}" -I "$BASE/internal/tls/allow?domain=example.com" | grep -qi "^content-type: application/json"'
check "heartbeat pings reach the API: an unknown ping address is a plain-text 404, not the app's page" '[ "$(status "$BASE/ping/AAAAAAAAAAAAAAAAAAAAAA")" = 404 ] && "${CURL[@]}" "$BASE/ping/AAAAAAAAAAAAAAAAAAAAAA" | grep -q "check the ping address"'
check "Stripe webhook rejects an unsigned request (400, or 503 if billing is off)" 'c=$(status -X POST -d "{}" "$BASE/api/v1/webhooks/stripe"); [ "$c" = 400 ] || [ "$c" = 503 ]'

echo "== security headers"
H="$(hdr "$BASE/")"
check "Content-Security-Policy is set and forbids framing" 'echo "$H" | grep -qi "^content-security-policy:.*frame-ancestors .none"'
check "CSP allows no inline scripts (script-src has no unsafe-inline)" '! echo "$H" | grep -i "^content-security-policy:" | grep -qE "script-src[^;]*unsafe-inline"'
check "CSP allows the Google Analytics script and data endpoints" 'echo "$H" | grep -i "^content-security-policy:" | grep -q "script-src[^;]*googletagmanager.com" && echo "$H" | grep -i "^content-security-policy:" | grep -q "connect-src[^;]*google-analytics.com"'
# A wildcard like *.analytics.google.com does not match analytics.google.com itself, so these hosts are listed by name (a browser blocks and logs each one that is missing).
check "CSP allows the Google Analytics and Google Ads conversion hosts by name" 'c=$(echo "$H" | grep -i "^content-security-policy:"); echo "$c" | grep -qE "connect-src[^;]*https://analytics.google.com" && echo "$c" | grep -qE "connect-src[^;]*https://ad.doubleclick.net" && echo "$c" | grep -qE "img-src[^;]*https://ad.doubleclick.net" && echo "$c" | grep -qE "connect-src[^;]*https://[*].google.co.uk" && echo "$c" | grep -qE "connect-src[^;]*https://[*].google.ca"'
# The OpenAI Ads pixel: its SDK and per-pixel configuration come from bzrcdn.openai.com, events go to bzr.openai.com (fetch/sendBeacon, image fallback).
check "CSP allows the OpenAI Ads pixel hosts" 'c=$(echo "$H" | grep -i "^content-security-policy:"); echo "$c" | grep -qE "script-src[^;]*https://bzrcdn.openai.com" && echo "$c" | grep -qE "connect-src[^;]*https://bzr.openai.com" && echo "$c" | grep -qE "connect-src[^;]*https://bzrcdn.openai.com" && echo "$c" | grep -qE "img-src[^;]*https://bzr.openai.com"'
check "The OpenAI pixel is not hard-coded in the page (the app loads it unless the visitor opted out)" '! "${CURL[@]}" "$BASE/" | grep -qi "oaiq"'
check "Google Analytics is not hard-coded in the page (the app loads it unless the visitor opted out)" '! "${CURL[@]}" "$BASE/" | grep -qi "googletagmanager"'
check "X-Content-Type-Options: nosniff"      'echo "$H" | grep -qi "^x-content-type-options: nosniff"'
check "X-Frame-Options: DENY"                'echo "$H" | grep -qi "^x-frame-options: DENY"'
check "no Server header leaks the software"  '! echo "$H" | grep -qi "^server:"'
case "$BASE" in https://*) check "HSTS is sent over HTTPS" 'echo "$H" | grep -qi "^strict-transport-security:.*max-age"' ;; esac
AH="$(hdr "$BASE/api/v1/plans")"
check "API responses are not cacheable"      'echo "$AH" | grep -qi "^cache-control:.*no-store"'
check "API sends no CORS headers (same-origin only)" '! hdr "$BASE/api/v1/plans" | grep -qi "^access-control-allow"'

echo "== internals are not exposed"
check "/metrics does not serve Prometheus data" '! "${CURL[@]}" "$BASE/metrics" | grep -q "go_goroutines\|hawkeye_http"'
check "/api/v1/metrics is not an API route"     '[ "$(status "$BASE/api/v1/metrics")" = 404 ]'
case "$BASE" in https://*)
  HTTP_BASE="http://${BASE#https://}"
  if [ -n "${SMOKE_HTTP_BASE:-}" ]; then HTTP_BASE="$SMOKE_HTTP_BASE"; fi
  check "plain HTTP redirects to HTTPS" 'loc=$("${CURL[@]}" -o /dev/null -w "%{http_code} %{redirect_url}" "$HTTP_BASE/"); echo "$loc" | grep -Eq "^30[1278] https://"' ;;
esac

if [ -n "$FULL_EMAIL" ]; then
  echo "== full account lifecycle (throwaway account $FULL_EMAIL)"
  JAR="$(mktemp)"; trap 'rm -f "$JAR"' EXIT
  PW="Smoke-$(openssl rand -hex 8)-Aa1"
  "${CURL[@]}" -c "$JAR" -b "$JAR" -o /dev/null "$BASE/api/v1/auth/me"
  csrf() { awk '$6=="csrf_token"{print $7}' "$JAR" | tail -1; }
  post() { "${CURL[@]}" -c "$JAR" -b "$JAR" -X POST -H "Content-Type: application/json" -H "X-CSRF-Token: $(csrf)" -d "$2" -w '\n%{http_code}' "$BASE/api/v1$1"; }
  R="$(post /auth/register "{\"email\":\"$FULL_EMAIL\",\"password\":\"$PW\"}")"
  check "register returns 201"                    '[ "$(echo "$R" | tail -1)" = 201 ]'
  check "session works (/auth/me returns the user)" '"${CURL[@]}" -b "$JAR" "$BASE/api/v1/auth/me" | grep -q "$FULL_EMAIL"'
  check "the session cookie is HttpOnly and Secure" 'grep -q "#HttpOnly_.*hawkeye_session" "$JAR" && awk "/hawkeye_session/{print \$4}" "$JAR" | grep -q TRUE || case "$BASE" in http://*) true;; *) false;; esac'
  if [ -n "$MAIL_API" ]; then
    sleep 2
    check "the verification email was delivered over SMTP" '"${CURL[@]}" "$MAIL_API/api/v1/messages" | grep -q "Verify your HawkEye"'
    ID="$("${CURL[@]}" "$MAIL_API/api/v1/messages" | jq_ "d['messages'][0]['ID']")"
    TOKEN="$("${CURL[@]}" "$MAIL_API/api/v1/message/$ID" | python3 -c "import sys,json,re; print(re.search(r'token=([A-Za-z0-9_-]+)', json.load(sys.stdin)['Text']).group(1))")"
    R="$(post /auth/verify-email "{\"token\":\"$TOKEN\"}")"
    check "the emailed link verifies the address (204)" '[ "$(echo "$R" | tail -1)" = 204 ]'
  fi
  if [ -n "$MAIL_API" ]; then
    R="$(post /contact "{\"category\":\"technical\",\"name\":\"Smoke Test\",\"email\":\"$FULL_EMAIL\",\"subject\":\"Smoke test message\",\"message\":\"This is an automated smoke test of the contact form.\"}")"
    check "the contact form is accepted (202)"      '[ "$(echo "$R" | tail -1)" = 202 ]'
    sleep 2
    check "support received the message, tagged, with Reply-To and branded HTML" '"${CURL[@]}" "$MAIL_API/api/v1/messages" | grep -q "\[Something isn.t working\] Smoke test message" && ID=$("${CURL[@]}" "$MAIL_API/api/v1/search?query=subject:%22Smoke+test+message%22" | jq_ "d[\"messages\"][0][\"ID\"]") && M=$("${CURL[@]}" "$MAIL_API/api/v1/message/$ID") && echo "$M" | grep -q "support@hawkeye.test" && echo "$M" | grep -q "hawkeye-logo.png"'
  fi
  EXPECT_TOTAL=1
  if [ -n "$MAIL_API" ]; then # POST monitors need a verified address, which only this mode can complete
    EXPECT_TOTAL=2
    R="$(post /monitors '{"name":"Smoke API monitor","url":"https://example.com","method":"POST","check_interval_seconds":600,"body":"{\"ping\":true}","auth":{"type":"bearer","secret":"smoke-secret-value"},"assertions":[{"type":"json_path","path":"ok","operator":"equals","value":"true"}]}')"
    check "an API monitor with a credential and a POST method can be created (201)" '[ "$(echo "$R" | tail -1)" = 201 ]'
    check "the credential is never returned, only that it is set" '! echo "$R" | grep -q smoke-secret-value && echo "$R" | grep -q "\"secret_set\":true"'
  fi
  R="$(post /monitors '{"name":"Smoke monitor","url":"https://example.com"}')"
  check "a monitor can be created (201)"          '[ "$(echo "$R" | tail -1)" = 201 ]'
  check "the dashboard summary works"             '"${CURL[@]}" -b "$JAR" "$BASE/api/v1/dashboard/summary" | grep -q "\"total\":$EXPECT_TOTAL"'
  R="$(post /account/delete "{\"password\":\"$PW\",\"confirm_email\":\"$FULL_EMAIL\"}")"
  check "account deletion returns 204"            '[ "$(echo "$R" | tail -1)" = 204 ]'
  R="$(post /auth/login "{\"email\":\"$FULL_EMAIL\",\"password\":\"$PW\"}")"
  check "the deleted account can no longer sign in" '[ "$(echo "$R" | tail -1)" = 401 ]'
fi

echo
echo "Result: $pass passed, $fail failed"
[ "$fail" -eq 0 ]
