#!/usr/bin/env python3
"""Tests for the scripts that read ~/.hawkeye-host.env: scripts/heartbeat.sh and scripts/backup-offsite.sh (the part that copies the settings).

curl, docker, age and rclone are stubs that record what they were asked to do.

    python3 -m unittest discover -s scripts -p 'test_*.py' -v
"""
import json
import os
import shutil
import stat
import subprocess
import tempfile
import unittest
from pathlib import Path

from test_fetch_secrets import Base, REQUIRED

HERE = Path(__file__).resolve().parent


class HostScriptBase(Base):
    def setUp(self):
        super().setUp()
        self.home = self.tmp / "home"
        self.home.mkdir()
        self.bin = self.tmp / "bin"
        self.bin.mkdir()
        self.calls = self.tmp / "calls.log"

    def stub(self, name, body):
        p = self.bin / name
        p.write_text("#!/bin/sh\n" + body)
        p.chmod(0o755)

    def env(self, **extra):
        e = {k: v for k, v in os.environ.items() if not k.startswith(("HAWKEYE_", "HEARTBEAT", "BACKUP", "AGE_", "HEALTHCHECK"))}
        e.update(HOME=str(self.home), PATH=f"{self.bin}:{os.environ['PATH']}")
        e.update(extra)
        return e

    def calls_text(self):
        return self.calls.read_text() if self.calls.exists() else ""


class HeartbeatTests(HostScriptBase):
    def setUp(self):
        super().setUp()
        self.stub("curl", f'echo "curl $*" >> "{self.calls}"\nexit 0\n')
        self.repo = self.tmp / "repo"
        (self.repo / "scripts").mkdir(parents=True)
        shutil.copy(HERE / "heartbeat.sh", self.repo / "scripts/heartbeat.sh")
        (self.repo / ".env.production").write_text("SITE_ADDRESS=hawkeye.test\n")

    def run_it(self):
        return subprocess.run(["bash", str(self.repo / "scripts/heartbeat.sh")], capture_output=True, text=True, env=self.env())

    def test_it_does_nothing_until_configured(self):
        self.assertEqual(self.run_it().returncode, 0)
        self.assertEqual(self.calls_text(), "")

    def test_the_host_file_from_the_secret_manager_is_enough(self):
        (self.home / ".hawkeye-host.env").write_text("BACKUP_BUCKET=b\nHEALTHCHECK_URL=https://hc-ping.com/abc\n")
        r = self.run_it()
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("https://hawkeye.test/readyz", self.calls_text())
        self.assertIn("curl -fsS -m 10 --retry 3 -o /dev/null https://hc-ping.com/abc", self.calls_text())

    def test_a_host_file_without_a_url_is_quiet_because_the_check_is_optional(self):
        (self.home / ".hawkeye-host.env").write_text("BACKUP_BUCKET=b\n")
        r = self.run_it()
        self.assertEqual((r.returncode, r.stderr, self.calls_text()), (0, "", ""))

    def test_the_older_heartbeat_file_still_works(self):
        (self.home / ".hawkeye-heartbeat.env").write_text("HEALTHCHECK_URL=https://hc-ping.com/old\n")
        self.assertEqual(self.run_it().returncode, 0)
        self.assertIn("https://hc-ping.com/old", self.calls_text())

    def test_the_older_file_without_a_url_is_still_an_error(self):
        (self.home / ".hawkeye-heartbeat.env").write_text("# empty\n")
        r = self.run_it()
        self.assertEqual(r.returncode, 1)
        self.assertIn("HEALTHCHECK_URL is not set", r.stderr)

    def test_the_secret_managers_value_wins_over_the_older_file(self):
        (self.home / ".hawkeye-heartbeat.env").write_text("HEALTHCHECK_URL=https://hc-ping.com/old\n")
        (self.home / ".hawkeye-host.env").write_text("HEALTHCHECK_URL=https://hc-ping.com/new\n")
        self.run_it()
        self.assertIn("https://hc-ping.com/new", self.calls_text())
        self.assertNotIn("hc-ping.com/old", self.calls_text())


class BackupSettingsCopyTests(HostScriptBase):
    """The encrypted copy of the settings that backup-offsite.sh uploads beside the database dump."""

    def setUp(self):
        super().setUp()
        self.out = self.tmp / "backups"
        self.out.mkdir()
        self.repo = self.tmp / "repo"
        (self.repo / "scripts").mkdir(parents=True)
        (self.repo / "deploy").mkdir()
        for name in ("backup-offsite.sh", "fetch-secrets.py"):
            shutil.copy(HERE / name, self.repo / "scripts" / name)
        shutil.copy(HERE.parent / "deploy/env.manifest", self.repo / "deploy/env.manifest")
        # backup.sh (the dump) is a stub that makes a dump file and its checksum.
        (self.repo / "scripts/backup.sh").write_text(
            f'#!/bin/sh\nwhile [ $# -gt 0 ]; do [ "$1" = --out ] && OUT="$2"; shift; done\n'
            f'echo dump > "$OUT/hawkeye-20260101T000000Z.dump.age"; echo sum > "$OUT/hawkeye-20260101T000000Z.dump.age.sha256"\n')
        (self.repo / "scripts/backup.sh").chmod(0o755)
        self.stub("docker", "exit 0\n")
        # age: with -o FILE it writes stdin there, marked so the test can tell it was "encrypted"; it also records who it was for.
        self.stub("age", f'echo "age $*" >> "{self.calls}"\nwhile [ $# -gt 0 ]; do [ "$1" = -o ] && O="$2"; shift; done\n{{ echo AGE-ENCRYPTED; cat; }} > "$O"\n')
        # rclone: records its arguments; `size` answers with the real size of the file in the staging directory.
        self.stub("rclone", f'echo "rclone $*" >> "{self.calls}"\n'
                            f'if [ "$1" = size ]; then n=$(wc -c < "{self.out}/$(basename "$2")" | tr -d " "); echo "{{\\"count\\":1,\\"bytes\\":$n}}"; fi\nexit 0\n')
        (self.home / ".hawkeye-host.env").write_text(
            "AGE_RECIPIENT=age1recipient\nBACKUP_ENDPOINT=ewr1.example\nBACKUP_BUCKET=bucket\nBACKUP_ACCESS_KEY=ak\nBACKUP_SECRET_KEY=sk\n")
        # regions.py healthcheck: like the real one, it answers only with HEALTHCHECKS_API_KEY set, and records the check it was asked for.
        (self.repo / "scripts/regions.py").write_text(
            f'import os, sys\nif not os.environ.get("HEALTHCHECKS_API_KEY"): sys.exit(3)\n'
            f'open("{self.calls}", "a").write("healthcheck " + " ".join(sys.argv[2:]) + "\\n")\n'
            f'print("https://hc-ping.com/" + sys.argv[2].replace(" ", "-"))\n')
        self.stub("curl", f'echo "curl $*" >> "{self.calls}"\nexit 0\n')

    def run_it(self, **env):
        return subprocess.run(["bash", str(self.repo / "scripts/backup-offsite.sh")], capture_output=True, text=True,
                              env=self.env(BACKUP_DIR=str(self.out), **env))

    def test_the_settings_are_encrypted_uploaded_and_not_kept_on_the_server(self):
        r = self.run_it(HAWKEYE_INFISICAL_ENV=str(self.creds))
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        calls = self.calls_text()
        self.assertIn("age -r age1recipient -o", calls)
        self.assertRegex(calls, r"rclone copy \S+hawkeye-secrets-\d{8}T\d{6}Z\.json\.age offsite:bucket/secrets/ --checksum")
        self.assertIn("rclone delete offsite:bucket/secrets/ --min-age 30d --include hawkeye-secrets-*", calls)
        self.assertIn("offsite settings copy ok", r.stdout)
        self.assertEqual(list(self.out.glob("hawkeye-secrets-*")), [], "the settings must not stay on this server")

    def test_what_gets_encrypted_is_the_whole_set_as_json(self):
        saved = self.tmp / "captured"
        self.stub("age", f'while [ $# -gt 0 ]; do [ "$1" = -o ] && O="$2"; shift; done\ncat > "{saved}"; echo x > "$O"\n')
        self.assertEqual(self.run_it(HAWKEYE_INFISICAL_ENV=str(self.creds)).returncode, 0)
        data = json.loads(saved.read_text())
        self.assertEqual(data["SESSION_SECRET"], REQUIRED["SESSION_SECRET"])
        self.assertIn("BACKUP_SECRET_KEY", data)

    def test_no_copy_is_made_without_credentials_for_the_secret_manager(self):
        r = self.run_it(HAWKEYE_INFISICAL_ENV=str(self.tmp / "missing.env"))
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertNotIn("secrets/", self.calls_text())
        self.assertIn("offsite backup ok", r.stdout)

    def test_a_failed_copy_is_reported_but_the_database_backup_still_succeeds(self):
        self.write_creds(INFISICAL_API_URL="http://127.0.0.1:9")
        r = self.run_it(HAWKEYE_INFISICAL_ENV=str(self.creds))
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("offsite backup ok", r.stdout)
        self.assertIn("WARNING: the encrypted copy of the settings was not made", r.stderr)
        self.assertNotIn("secrets/", self.calls_text())
        self.assertEqual(list(self.out.glob("hawkeye-secrets-*")), [])

    def pings(self):
        return [l for l in self.calls_text().splitlines() if l.startswith("curl")]

    def test_each_night_reports_to_two_daily_checks(self):
        r = self.run_it(HAWKEYE_INFISICAL_ENV=str(self.creds), HEALTHCHECKS_API_KEY="k")
        self.assertEqual(r.returncode, 0, r.stderr)
        calls = self.calls_text()
        # A day between reports and 3 hours' grace: a night that never runs alerts too.
        self.assertIn("healthcheck HawkEye nightly backup 86400 10800", calls)
        self.assertIn("healthcheck HawkEye settings copy 86400 10800", calls)
        pings = self.pings()
        self.assertEqual(len(pings), 2, pings)
        self.assertTrue(pings[0].endswith("hc-ping.com/HawkEye-nightly-backup"), pings)
        self.assertTrue(pings[1].endswith("hc-ping.com/HawkEye-settings-copy"), pings)

    def test_a_failed_settings_copy_alerts_and_says_why(self):
        self.write_creds(INFISICAL_API_URL="http://127.0.0.1:9")
        r = self.run_it(HAWKEYE_INFISICAL_ENV=str(self.creds), HEALTHCHECKS_API_KEY="k")
        self.assertEqual(r.returncode, 0, r.stderr)
        pings = self.pings()
        self.assertTrue(pings[0].endswith("hc-ping.com/HawkEye-nightly-backup"), pings)
        self.assertIn("hc-ping.com/HawkEye-settings-copy/fail", pings[1])
        self.assertIn("reading the settings from the secret manager failed", pings[1])
        self.assertIn("The database backup is fine", pings[1])
        self.assertNotIn(REQUIRED["SESSION_SECRET"], self.calls_text() + r.stderr, "no setting's value may reach the alert or the log")

    def test_a_failed_upload_of_the_settings_copy_alerts(self):
        self.stub("rclone", f'echo "rclone $*" >> "{self.calls}"\n'
                            f'case "$*" in *secrets/*) exit 1;; esac\n'
                            f'if [ "$1" = size ]; then n=$(wc -c < "{self.out}/$(basename "$2")" | tr -d " "); echo "{{\\"count\\":1,\\"bytes\\":$n}}"; fi\nexit 0\n')
        r = self.run_it(HAWKEYE_INFISICAL_ENV=str(self.creds), HEALTHCHECKS_API_KEY="k")
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("uploading the encrypted copy to bucket/secrets/ failed", self.pings()[-1])
        self.assertEqual(list(self.out.glob("hawkeye-secrets-*")), [])

    def test_a_failed_dump_alerts_with_the_step_it_stopped_at(self):
        (self.repo / "scripts/backup.sh").write_text("#!/bin/sh\necho 'pg_dump: connection refused' >&2\nexit 1\n")
        r = self.run_it(HAWKEYE_INFISICAL_ENV=str(self.creds), HEALTHCHECKS_API_KEY="k")
        self.assertNotEqual(r.returncode, 0)
        pings = self.pings()
        self.assertEqual(len(pings), 1, pings)
        self.assertIn("hc-ping.com/HawkEye-nightly-backup/fail", pings[0])
        self.assertIn("failed while taking the dump", pings[0])
        self.assertNotIn("secrets/", self.calls_text(), "no settings copy after a failed dump")

    def test_an_upload_of_the_wrong_size_alerts(self):
        self.stub("rclone", f'echo "rclone $*" >> "{self.calls}"\n[ "$1" = size ] && echo \'{{"count":1,"bytes":1}}\'\nexit 0\n')
        r = self.run_it(HAWKEYE_INFISICAL_ENV=str(self.tmp / "missing.env"), HEALTHCHECKS_API_KEY="k")
        self.assertNotEqual(r.returncode, 0)
        self.assertIn("upload size mismatch", r.stderr)
        self.assertIn("failed while checking the uploaded size", self.pings()[0])

    def test_a_missing_setting_alerts(self):
        (self.home / ".hawkeye-host.env").write_text("BACKUP_ENDPOINT=ewr1.example\n")
        r = self.run_it(HEALTHCHECKS_API_KEY="k")
        self.assertNotEqual(r.returncode, 0)
        self.assertIn("failed while reading its settings", self.pings()[0])

    def test_nothing_is_reported_without_a_healthchecks_key(self):
        self.write_creds(INFISICAL_API_URL="http://127.0.0.1:9")
        r = self.run_it(HAWKEYE_INFISICAL_ENV=str(self.creds))
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertEqual(self.pings(), [])

    def test_the_host_file_supplies_the_backup_settings(self):
        # No older ~/.hawkeye-backup.env exists in this test: the settings come from the secret manager's file alone.
        r = self.run_it(HAWKEYE_INFISICAL_ENV=str(self.tmp / "missing.env"))
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("offsite:bucket/db/", self.calls_text())


if __name__ == "__main__":
    unittest.main()


class RebuildCredentialsTests(HostScriptBase):
    """scripts/rebuild.sh credentials: giving an existing server the one file it needs (ssh and scp are stubs)."""

    def setUp(self):
        super().setUp()
        self.repo = self.tmp / "repo"
        for d in ("scripts", "deploy", "infra"):
            (self.repo / d).mkdir(parents=True)
        shutil.copy(HERE / "rebuild.sh", self.repo / "scripts/rebuild.sh")
        shutil.copy(HERE / "fetch-secrets.py", self.repo / "scripts/fetch-secrets.py")
        shutil.copy(HERE.parent / "deploy/env.manifest", self.repo / "deploy/env.manifest")
        self.stub("scp", f'echo "scp $*" >> "{self.calls}"\nexit 0\n')
        self.stub("ssh", f'echo "ssh $*" >> "{self.calls}"\nexit 0\n')
        self.secrets = self.tmp / "secrets"
        self.secrets.mkdir()
        self.creds.rename(self.secrets / ".hawkeye-infisical.env")
        self.creds = self.secrets / ".hawkeye-infisical.env"

    def run_it(self, *args):
        return subprocess.run(["bash", str(self.repo / "scripts/rebuild.sh"), *args], capture_output=True, text=True,
                              env=self.env(HAWKEYE_SECRETS_DIR=str(self.secrets)))

    def test_the_credentials_go_to_the_server_after_they_are_proven_to_work_here(self):
        r = self.run_it("credentials", "--host", "203.0.113.7")
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        calls = self.calls_text()
        self.assertIn(f"{self.creds} deploy@203.0.113.7:.hawkeye-infisical.env", calls)
        self.assertIn("chmod 600 ~/.hawkeye-infisical.env", calls)
        self.assertIn("scripts/sync-secrets.sh --check", calls)
        self.assertNotIn("hawkeye.test", r.stdout + r.stderr, "settings must never be printed")

    def test_credentials_that_do_not_work_are_not_copied_anywhere(self):
        self.api.login_status = 401
        r = self.run_it("credentials", "--host", "203.0.113.7")
        self.assertNotEqual(r.returncode, 0)
        self.assertIn("do not work from here", r.stderr)
        self.assertEqual(self.calls_text(), "")

    def test_it_needs_a_host_and_a_credentials_file(self):
        self.assertIn("which server", self.run_it("credentials").stderr)
        self.creds.unlink()
        self.assertIn("no credentials file", self.run_it("credentials", "--host", "203.0.113.7").stderr)

    def test_dry_run_copies_nothing(self):
        r = self.run_it("credentials", "--host", "203.0.113.7", "--dry-run")
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("[dry-run]", r.stdout)
        self.assertEqual(self.calls_text(), "")


class EgressFilterTests(HostScriptBase):
    """deploy/egress-filter.sh: TCP to the public internet only on the allowed ports, after the explicit allows and the private-range drops."""

    def run_apply(self):
        self.stub("id", 'echo 0\n')
        self.stub("iptables", f'echo "$*" >> "{self.calls}"\n')
        r = subprocess.run(["bash", str(HERE.parent / "deploy" / "egress-filter.sh"), "apply"], capture_output=True, text=True,
                           env=self.env(ALLOW_DNS="1.1.1.1", ALLOW_TCP="10.0.0.5:5432"))
        self.assertEqual(r.returncode, 0, r.stderr)
        return [l for l in self.calls_text().splitlines() if l.startswith("-w -A HAWKEYE-WORKER-EGRESS")]

    def test_tcp_is_limited_to_the_allowed_ports_and_explicit_allows_come_first(self):
        rules = self.run_apply()
        allow_db = next(i for i, l in enumerate(rules) if "-d 10.0.0.5 --dport 5432" in l)
        first_drop = next(i for i, l in enumerate(rules) if l.endswith("-j DROP"))
        multiport = [i for i, l in enumerate(rules) if "multiport" in l]
        tcp_drop = rules.index("-w -A HAWKEYE-WORKER-EGRESS -p tcp -j DROP")
        self.assertLess(allow_db, first_drop)
        self.assertTrue(multiport)
        self.assertTrue(all(first_drop < i < tcp_drop for i in multiport))
        self.assertEqual(rules[-1], "-w -A HAWKEYE-WORKER-EGRESS -j ACCEPT")
        ports = ",".join(rules[i].split("--dports ")[1].split()[0] for i in multiport).split(",")
        self.assertTrue(all(len(rules[i].split("--dports ")[1].split()[0].split(",")) <= 15 for i in multiport))
        self.assertIn("443", ports)
        self.assertIn("5432", ports)
        for never in ("23", "25", "139", "445", "2375", "11211"):
            self.assertNotIn(never, ports)

    def test_ports_hawkeye_itself_needs_are_accepted_before_the_tcp_drop(self):
        rules = self.run_apply()
        tcp_drop = rules.index("-w -A HAWKEYE-WORKER-EGRESS -p tcp -j DROP")
        accepted = set()
        for l in rules[:tcp_drop]:
            if "--dports " in l and l.endswith("-j ACCEPT"):
                accepted.update(l.split("--dports ")[1].split()[0].split(","))
        for infra in ("43", "465", "587", "2465", "2525", "2587"):  # WHOIS and SMTP submission
            self.assertIn(infra, accepted)
        self.assertNotIn("25", accepted)


class EgressFilterStateTests(HostScriptBase):
    """deploy/egress-filter.sh records which copy of itself it applied, so a release can tell whether its rules are the ones loaded."""

    def run_filter(self, action, state):
        self.stub("id", 'echo 0\n')
        self.stub("iptables", 'exit 0\n')
        return subprocess.run(["bash", str(HERE.parent / "deploy" / "egress-filter.sh"), action], capture_output=True, text=True,
                              env=self.env(ALLOW_DNS="1.1.1.1", EGRESS_STATE=str(state)))

    def test_apply_records_its_fingerprint_and_remove_forgets_it(self):
        import hashlib
        state = self.tmp / "egress.sha256"
        self.assertEqual(self.run_filter("apply", state).returncode, 0)
        want = hashlib.sha256((HERE.parent / "deploy" / "egress-filter.sh").read_bytes()).hexdigest()
        self.assertEqual(state.read_text().strip(), want)
        self.run_filter("remove", state)
        self.assertFalse(state.exists())

    def test_a_state_file_that_cannot_be_written_does_not_stop_the_rules(self):
        r = self.run_filter("apply", self.tmp / "missing-dir" / "egress.sha256")
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("next release reloads them", r.stderr)


class EgressRefreshTests(HostScriptBase):
    """scripts/egress-refresh.sh: reload the worker firewall when this release changed it, prove it every time, and report the result."""

    def setUp(self):
        super().setUp()
        self.repo = self.tmp / "repo"
        (self.repo / "scripts").mkdir(parents=True)
        (self.repo / "deploy").mkdir()
        shutil.copy(HERE / "egress-refresh.sh", self.repo / "scripts" / "egress-refresh.sh")
        (self.repo / "deploy" / "egress-filter.sh").write_text("# the rules\n")
        self.state = self.tmp / "egress.sha256"
        log = self.calls
        p = self.repo / "scripts" / "verify-egress.sh"
        p.write_text(f'#!/bin/sh\necho "verify" >> "{log}"\necho "  PASS something"\n[ -f "{self.tmp}/verify-fails" ] && {{ echo "  FAIL reached public port 25"; echo "Result: 1 passed, 1 failed"; exit 1; }}\necho "Result: 1 passed, 0 failed"\n')
        p.chmod(0o755)
        r = self.repo / "scripts" / "regions.py"
        r.write_text('import sys\nprint("https://hc-ping.com/" + sys.argv[2].replace(" ", "-"))\n')
        self.stub("sudo", f'echo "sudo $*" >> "{log}"\n[ ! -f "{self.tmp}/sudo-fails" ]\n')
        self.stub("curl", f'echo "curl $*" >> "{log}"\n')

    def refresh(self, *args):
        return subprocess.run(["bash", str(self.repo / "scripts" / "egress-refresh.sh"), *args], capture_output=True, text=True,
                              env=self.env(EGRESS_STATE=str(self.state), HAWKEYE_HOST_ENV=str(self.tmp / "none")), timeout=60)

    def loaded(self):
        import hashlib
        self.state.write_text(hashlib.sha256((self.repo / "deploy" / "egress-filter.sh").read_bytes()).hexdigest() + "\n")

    def test_rules_this_release_changed_are_reloaded_then_proven(self):
        r = self.refresh()
        self.assertEqual(r.returncode, 0, r.stderr)
        lines = self.calls_text().splitlines()
        self.assertEqual(lines, ["sudo -n systemctl restart hawkeye-egress", "verify"])

    def test_rules_already_loaded_are_only_proven(self):
        self.loaded()
        self.assertEqual(self.refresh().returncode, 0)
        self.assertEqual(self.calls_text().splitlines(), ["verify"])

    def test_a_failed_proof_fails_and_reports_what_failed(self):
        self.loaded()
        (self.tmp / "verify-fails").write_text("")
        r = self.refresh("--report", "primary")
        self.assertEqual(r.returncode, 1)
        self.assertIn("FAIL reached public port 25", r.stdout)
        ping = next(l for l in self.calls_text().splitlines() if l.startswith("curl"))
        self.assertIn("hc-ping.com/HawkEye-egress-firewall-primary/fail", ping)
        self.assertIn("FAIL reached public port 25", ping)

    def test_a_passing_proof_reports_success(self):
        self.loaded()
        self.assertEqual(self.refresh("--report", "primary").returncode, 0)
        ping = next(l for l in self.calls_text().splitlines() if l.startswith("curl"))
        self.assertTrue(ping.rstrip().endswith("hc-ping.com/HawkEye-egress-firewall-primary"), ping)

    def test_nothing_is_reported_without_report(self):
        self.loaded()
        self.refresh()
        self.assertFalse(any(l.startswith("curl") for l in self.calls_text().splitlines()))

    def test_rules_that_cannot_be_reloaded_fail_without_a_proof(self):
        (self.tmp / "sudo-fails").write_text("")
        r = self.refresh("--report", "primary")
        self.assertEqual(r.returncode, 1)
        self.assertIn("could not be reloaded", r.stderr)
        self.assertNotIn("verify", self.calls_text().splitlines())
        self.assertIn("/fail", self.calls_text())


class VerifyEgressUfwTests(HostScriptBase):
    """scripts/verify-egress.sh opens its listener port to the ordinary docker network in ufw for the run, and removes only a rule it added."""

    def run_verify(self, ufw_status="Status: active", ufw_allow="Rule added"):
        log = self.calls
        self.stub("python3", "exec sleep 30\n")
        self.stub("sleep", "exit 0\n")
        self.stub("sudo", '[ "$1" = "-n" ] && shift\nexec "$@"\n')
        self.stub("docker", f'echo "docker $*" >> "{log}"\n'
                            'case "$1 $2" in "network inspect") [ "$3" = bridge ] && echo 172.17.0.0/16; exit 0 ;; esac\nexit 1\n')
        self.stub("ufw", f'echo "ufw $*" >> "{log}"\n'
                         f'case "$1" in status) echo "{ufw_status}" ;; allow) echo "{ufw_allow}" ;; esac\n')
        r = subprocess.run(["bash", str(HERE / "verify-egress.sh")], capture_output=True, text=True, env=self.env(), timeout=60)
        return r, self.calls_text().splitlines()

    RULE = "from 172.17.0.0/16 to any port 18999 proto tcp"

    def test_the_port_is_opened_before_the_probes_and_closed_after_them(self):
        r, lines = self.run_verify()
        added = lines.index(f"ufw allow {self.RULE}")
        removed = lines.index(f"ufw delete allow {self.RULE}")
        probes = [i for i, l in enumerate(lines) if l.startswith("docker run")]
        self.assertTrue(probes)
        self.assertTrue(all(added < i < removed for i in probes))
        self.assertIn("opened port 18999", r.stdout)

    def test_a_rule_that_was_already_there_is_left_alone(self):
        _, lines = self.run_verify(ufw_allow="Skipping adding existing rule")
        self.assertIn(f"ufw allow {self.RULE}", lines)
        self.assertFalse(any(l.startswith("ufw delete") for l in lines))

    def test_nothing_is_changed_when_ufw_is_off(self):
        _, lines = self.run_verify(ufw_status="Status: inactive")
        self.assertFalse(any(l.startswith(("ufw allow", "ufw delete")) for l in lines))


class RegionalSyncSharesTheDenyList(unittest.TestCase):
    def test_regional_workers_get_the_deny_list(self):
        text = (HERE / "regional-sync.sh").read_text()
        shared = next(l for l in text.splitlines() if l.startswith("SHARED="))
        self.assertIn("CHECK_DENY_ADDRESSES", shared)
