#!/usr/bin/env python3
"""The check locations, from their one source: infra/regions.json. OpenTofu reads the same file, and nothing else defines them.

    {"primary": {"name": "New York", "country": "US"},
     "workers": {"eu-central": {"name": "Amsterdam", "country": "NL", "vultr_region": "ams", "tunnel_ip": "10.66.0.2", "launched": false}}}

"name" is what customers see; "country" (optional, a two-letter code such as US or NL) puts that country's flag beside it. A country needs its flag
in web/src/assets/flags (web/src/flags.test.ts checks).

A worker exists as soon as it is listed. "launched" is the switch customers see: only launched regions reach CHECK_REGIONS, so a new worker can run
and be proven first, and going live is a reviewed pull request that flips one word. The primary's code is always "primary": results are stored under it.

    scripts/regions.py validate
    scripts/regions.py check-regions              CHECK_REGIONS for the production server (nothing when no region is launched)
    scripts/regions.py worker-check-regions CODE  the same, plus that worker's own region: it has to be valid there before launch
    scripts/regions.py workers                    one "CODE TUNNEL_IP" per line
    scripts/regions.py apply-env FILE             make CHECK_REGIONS in an .env file match
    scripts/regions.py apply-deny FILE LINKS [ADDRESS ...]
                                                  make CHECK_DENY_OWN in an .env file list HawkEye's own public addresses: the ADDRESSes
                                                  given (this server's) and every linked worker's in LINKS (~/.hawkeye-regional-links)
    scripts/regions.py healthcheck NAME TIMEOUT GRACE
                                                  create or find a healthchecks.io check and print its ping URL (needs HEALTHCHECKS_API_KEY)
"""
import ipaddress
import json
import os
import re
import sys
import tempfile
import urllib.error
import urllib.request
from pathlib import Path

FILE = Path(os.environ.get("HAWKEYE_REGIONS_FILE") or Path(__file__).resolve().parent.parent / "infra" / "regions.json")
HEALTHCHECKS_API = os.environ.get("HEALTHCHECKS_API", "https://healthchecks.io/api/v3/checks/")
CODE_RE = re.compile(r"^[a-z0-9][a-z0-9-]{0,18}[a-z0-9]$")  # the same rule as internal/regions
TUNNEL_RE = re.compile(r"^10\.66\.0\.([2-9]|[1-9][0-9]|1[0-9][0-9]|2[0-4][0-9]|25[0-4])$")
BAD_NAME = re.compile(r"[,:'\"\n]")  # CHECK_REGIONS is separated by commas and colons, and written in single quotes
COUNTRY_RE = re.compile(r"^[A-Z]{2}$")  # ISO 3166-1 alpha-2, as internal/regions expects


def load():
    if not FILE.exists():  # a release from before this file existed
        return {"primary": {"name": "Primary"}, "workers": {}}
    data = json.loads(FILE.read_text())
    problems = problems_in(data)
    if problems:
        sys.exit("regions.json: " + "; ".join(problems))
    return data


def problems_in(data):
    out = []
    if BAD_NAME.search(data.get("primary", {}).get("name", "")) or not data.get("primary", {}).get("name"):
        out.append("primary needs a name, without commas, colons or quotes")
    for code, r in [("primary", data.get("primary", {}))] + list(data.get("workers", {}).items()):
        if "country" in r and not COUNTRY_RE.match(str(r["country"])):
            out.append(f"{code}: country must be a two-letter code in capitals, such as US or NL")
    seen = set()
    for code, w in data.get("workers", {}).items():
        if not CODE_RE.match(code) or code == "primary":
            out.append(f"{code}: use 2 to 20 lowercase letters, digits or hyphens, and not \"primary\"")
        if not w.get("name") or BAD_NAME.search(w["name"]):
            out.append(f"{code}: needs a name, without commas, colons or quotes")
        if not w.get("vultr_region"):
            out.append(f"{code}: needs a vultr_region")
        if not isinstance(w.get("launched"), bool):
            out.append(f"{code}: launched must be true or false")
        ip = w.get("tunnel_ip", "")
        if not TUNNEL_RE.match(ip):
            out.append(f"{code}: tunnel_ip must be 10.66.0.2 to 10.66.0.254")
        if ip in seen:
            out.append(f"{code}: tunnel_ip {ip} is already taken")
        seen.add(ip)
    return out


def region_list(data, include=None):
    codes = sorted(c for c, w in data["workers"].items() if w["launched"] or c == include)
    if not codes:
        return ""
    def entry(code, r):
        return f"{code}:{r['name']}" + (f":{r['country']}" if r.get("country") else "")
    return ",".join([entry("primary", data["primary"])] + [entry(c, data["workers"][c]) for c in codes])


def apply_env(path, value, key="CHECK_REGIONS", quote=True):
    path = Path(path)
    # Replaced where it stands: scripts/deploy.sh compares the settings as text, and a line that moved would look like a change and restart production.
    new = f"{key}='{value}'" if quote else f"{key}={value}"
    lines, found = [], False
    for line in path.read_text().splitlines():
        if not line.startswith(f"{key}="):
            lines.append(line)
        elif value and not found:
            lines.append(new)
            found = True
    if value and not found:
        lines.append(new)
    fd, tmp = tempfile.mkstemp(dir=path.parent, prefix=path.name + ".")
    with os.fdopen(fd, "w") as f:
        f.write("\n".join(lines) + "\n")
    os.chmod(tmp, path.stat().st_mode & 0o777)
    os.replace(tmp, path)


def own_addresses(links, given):
    """HawkEye's own public IPv4 addresses, sorted: the ones given (this server's) and the second field of each line of the links file. Private,
    tunnel and Docker addresses are left out (TCP checks refuse those anyway), and so is anything that is not an address."""
    found = set()
    words = list(given)
    if links and Path(links).exists():
        words += [line.split()[1] for line in Path(links).read_text().splitlines() if len(line.split()) >= 2]
    for word in words:
        try:
            ip = ipaddress.ip_address(word.split("/")[0])
        except ValueError:
            continue
        if ip.version == 4 and ip.is_global:
            found.add(ip)
    return ",".join(str(ip) for ip in sorted(found))


def healthcheck(name, timeout, grace):
    key = os.environ.get("HEALTHCHECKS_API_KEY", "")
    if not key:
        return 3
    # "unique" makes this an upsert, so running it on every deploy is safe. The key goes in the body: on a command line, it would be visible in `ps`.
    body = json.dumps({"api_key": key, "name": name, "timeout": int(timeout), "grace": int(grace), "channels": "*", "unique": ["name"]}).encode()
    # Our own User-Agent: services behind Cloudflare may refuse Python's default (Infisical did, error 1010).
    req = urllib.request.Request(HEALTHCHECKS_API, data=body, headers={"Content-Type": "application/json", "User-Agent": "hawkeye-regions/1"}, method="POST")
    try:
        with urllib.request.urlopen(req, timeout=15) as r:
            print(json.load(r)["ping_url"])
        return 0
    except (urllib.error.URLError, KeyError, ValueError) as e:
        print(f"healthchecks.io: {e}", file=sys.stderr)
        return 1


def main(argv):
    cmd = argv[0] if argv else ""
    if cmd == "healthcheck" and len(argv) == 4:
        return healthcheck(*argv[1:])
    data = load()
    if cmd == "validate":
        return 0
    if cmd == "check-regions":
        print(region_list(data))
    elif cmd == "worker-check-regions" and len(argv) == 2 and argv[1] in data["workers"]:
        print(region_list(data, include=argv[1]))
    elif cmd == "workers":
        for code, w in sorted(data["workers"].items()):
            print(code, w["tunnel_ip"])
    elif cmd == "apply-env" and len(argv) == 2:
        apply_env(argv[1], region_list(data))
    elif cmd == "apply-deny" and len(argv) >= 3:
        apply_env(argv[1], own_addresses(argv[2], argv[3:]), key="CHECK_DENY_OWN", quote=False)
    else:
        print(__doc__, file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
