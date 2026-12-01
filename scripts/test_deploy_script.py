#!/usr/bin/env python3
"""Tests for scripts/deploy.sh: how a release treats the settings, and what a failure puts back.

It runs the real script in a throwaway git repository, with stubs for docker and the smoke test and the fake Infisical from
test_fetch_secrets.py. Needs flock (Linux): the tests are skipped where it is missing (macOS); CI runs them.

    python3 -m unittest discover -s scripts -p 'test_*.py' -v
"""
import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

from test_fetch_secrets import Base, REQUIRED, fs

HERE = Path(__file__).resolve().parent


@unittest.skipUnless(shutil.which("flock") and shutil.which("git"), "needs flock and git (Linux)")
class DeployScriptTests(Base):
    def setUp(self):
        super().setUp()
        t = self.tmp
        self.home = t / "home"
        self.home.mkdir()
        self.bin = t / "bin"
        self.bin.mkdir()
        self.log = t / "docker.log"
        # docker is a stub that records what it was asked to do.
        (self.bin / "docker").write_text(f'#!/bin/sh\necho "docker $*" >> "{self.log}"\nexit 0\n')
        (self.bin / "docker").chmod(0o755)
        # A bare "origin" and a working copy with two commits, holding the real deploy and settings scripts and stubs for the rest.
        origin, self.repo = t / "origin.git", t / "repo"
        self.git(t, "init", "-q", "--bare", "-b", "main", str(origin))
        self.git(t, "clone", "-q", str(origin), str(self.repo))
        for d in ("scripts", "deploy"):
            (self.repo / d).mkdir()
        for name in ("deploy.sh", "sync-secrets.sh", "fetch-secrets.py", "regions.py"):
            shutil.copy(HERE / name, self.repo / "scripts" / name)
        (self.repo / "infra").mkdir()
        (self.repo / "infra/regions.json").write_text('{"primary": {"name": "US East"}, "workers": {}}')
        # Records that it ran, and fails when the test asks it to.
        (self.repo / "scripts/regional-sync.sh").write_text('#!/bin/sh\necho regional-sync >> "$HOME/events"\n[ ! -f "$HOME/sync-fails" ]\n')
        (self.repo / "scripts/regional-link.sh").write_text('#!/bin/sh\necho "regional-link $*" >> "$HOME/events"\n[ ! -f "$HOME/link-fails" ]\n')
        (self.repo / "scripts/egress-refresh.sh").write_text('#!/bin/sh\necho "egress-refresh $*" >> "$HOME/events"\n[ ! -f "$HOME/egress-fails" ]\n')
        # This server's addresses, as `ip -4 -o addr show scope global` prints them: none unless a test writes some.
        (self.bin / "ip").write_text('#!/bin/sh\n[ ! -f "$HOME/ip-addrs" ] || cat "$HOME/ip-addrs"\n')
        (self.bin / "ip").chmod(0o755)
        shutil.copy(HERE.parent / "deploy" / "env.manifest", self.repo / "deploy" / "env.manifest")
        (self.repo / "scripts/backup-offsite.sh").write_text("#!/bin/sh\necho backup-ran >> \"$HOME/events\"\n")
        # The smoke test fails while the settings contain SMOKE=fail.
        (self.repo / "scripts/smoke.sh").write_text('#!/bin/sh\ngrep -q "^SMOKE=fail" "$(dirname "$0")/../.env.production" && exit 1\nexit 0\n')
        for f in (self.repo / "scripts").glob("*.sh"):
            f.chmod(0o755)
        (self.repo / ".gitignore").write_text(".env.*\n.deploy.lock\n")
        (self.repo / "deploy/docker-compose.prod.yml").write_text("services: {}\n")
        (self.repo / "deploy/docker-compose.local-db.yml").write_text("services: {}\n")
        self.commit("one")
        (self.repo / "deploy/marker").write_text("two\n")
        self.commit("two")
        self.git(self.repo, "push", "-q", "origin", "main")
        self.sha1, self.sha2 = self.git(self.repo, "rev-parse", "HEAD~1").strip(), self.git(self.repo, "rev-parse", "HEAD").strip()
        self.git(self.repo, "reset", "-q", "--hard", self.sha1)  # the server is running the first commit
        self.env_file = self.repo / ".env.production"
        self.env_file.write_text("SITE_ADDRESS=hawkeye.test\nOLD=1\nAPP_VERSION=" + self.sha1[:12] + "\n")
        self.creds.rename(self.home / ".hawkeye-infisical.env")
        self.creds = self.home / ".hawkeye-infisical.env"

    def git(self, cwd, *args):
        env = dict(os.environ, GIT_AUTHOR_NAME="t", GIT_AUTHOR_EMAIL="t@t", GIT_COMMITTER_NAME="t", GIT_COMMITTER_EMAIL="t@t")
        return subprocess.run(["git", *args], cwd=cwd, env=env, capture_output=True, text=True, check=True).stdout

    def commit(self, msg):
        self.git(self.repo, "add", "-A")
        self.git(self.repo, "commit", "-q", "-m", msg)

    def deploy(self, *args, ssh_command=None, no_creds=False):
        env = dict(os.environ, HOME=str(self.home), PATH=f"{self.bin}:{os.environ['PATH']}", HEALTH_TRIES="1", HEALTH_WAIT="0")
        env.pop("SSH_ORIGINAL_COMMAND", None)
        if ssh_command:
            env["SSH_ORIGINAL_COMMAND"] = ssh_command
        if no_creds and self.creds.exists():
            self.creds.unlink()
        return subprocess.run(["bash", str(self.repo / "scripts/deploy.sh"), *args], cwd=self.repo, capture_output=True, text=True, env=env)

    def head(self):
        return self.git(self.repo, "rev-parse", "HEAD").strip()

    def settings(self):
        return fs.parse_env_text(self.env_file.read_text())

    def docker_calls(self):
        return self.log.read_text().splitlines() if self.log.exists() else []

    def events(self):
        f = self.home / "events"
        return f.read_text().splitlines() if f.exists() else []

    def launch_a_region(self):
        """A new commit on origin, as a merged pull request that launches eu-central. Returns its sha."""
        here = self.head()
        self.git(self.repo, "checkout", "-q", "main")
        self.git(self.repo, "reset", "-q", "--hard", self.sha2)
        (self.repo / "infra/regions.json").write_text('{"primary": {"name": "US East"}, "workers": {"eu-central": {"name": "Europe", "vultr_region": "fra", "tunnel_ip": "10.66.0.2", "launched": true}}}')
        self.commit("launch")
        self.git(self.repo, "push", "-q", "origin", "main")
        sha = self.head()
        self.git(self.repo, "reset", "-q", "--hard", here)
        return sha

    def add_monitoring(self):
        """A new commit on origin that brings deploy/docker-compose.monitoring.yml (our own alerting). Returns its sha."""
        here = self.head()
        self.git(self.repo, "checkout", "-q", "main")
        self.git(self.repo, "reset", "-q", "--hard", self.sha2)
        (self.repo / "deploy/docker-compose.monitoring.yml").write_text("services: {}\n")
        self.commit("monitoring")
        self.git(self.repo, "push", "-q", "origin", "main")
        sha = self.head()
        self.git(self.repo, "reset", "-q", "--hard", here)
        return sha

    def change_the_deploy_script(self):
        """A new commit on origin whose scripts/deploy.sh records each run of itself. Returns its sha."""
        here = self.head()
        self.git(self.repo, "checkout", "-q", "main")
        self.git(self.repo, "reset", "-q", "--hard", self.sha2)
        script = self.repo / "scripts/deploy.sh"
        script.write_text(script.read_text().replace("main() {\n", 'main() {\n  echo new-deploy-script >> "$HOME/events"\n', 1))
        self.commit("deploy script")
        self.git(self.repo, "push", "-q", "origin", "main")
        sha = self.head()
        self.git(self.repo, "reset", "-q", "--hard", here)
        return sha

    # ---- a release that changes this script ----

    def test_a_release_that_changes_the_deploy_script_runs_the_new_copy_once(self):
        sha = self.change_the_deploy_script()
        r = self.deploy(sha, no_creds=True)
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertIn("deploying " + sha[:12] + " again with the new copy", r.stdout)
        self.assertEqual(self.events().count("new-deploy-script"), 1, self.events())
        self.assertEqual(self.head(), sha)

    def test_a_release_that_leaves_the_deploy_script_alone_runs_once(self):
        r = self.deploy(self.sha2, no_creds=True)
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertNotIn("again with the new copy", r.stdout)

    # ---- our own alerting ----

    def test_a_release_with_the_monitoring_file_starts_prometheus_and_alertmanager_too(self):
        r = self.deploy(self.add_monitoring(), no_creds=True)
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        ups = [c for c in self.docker_calls() if " up -d" in c]
        self.assertTrue(ups and all("-f deploy/docker-compose.monitoring.yml" in c for c in ups), ups)
        # A running Prometheus would keep the previous release's rules: the release restarts both, after starting the stack.
        calls = self.docker_calls()
        restarts = [i for i, c in enumerate(calls) if c.endswith("restart prometheus alertmanager")]
        self.assertTrue(restarts and restarts[-1] > calls.index(ups[-1]), calls)

    def test_a_release_without_the_monitoring_file_restarts_nothing_extra(self):
        r = self.deploy(self.sha2, no_creds=True)
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertFalse(any("restart" in c for c in self.docker_calls()), self.docker_calls())

    def test_a_rollback_to_a_release_without_the_monitoring_file_still_starts(self):
        self.api.secrets["SMOKE"] = "fail"
        r = self.deploy(self.add_monitoring())
        self.assertEqual(r.returncode, 1)
        self.assertEqual(self.head(), self.sha1)
        ups = [c for c in self.docker_calls() if " up -d" in c]
        self.assertIn("-f deploy/docker-compose.monitoring.yml", ups[0], "the failed release ran with it")
        self.assertNotIn("monitoring", ups[-1], "the release rolled back to has no such file, so compose must not be given it")

    # ---- regional workers ----

    def test_workers_are_updated_after_a_healthy_deploy(self):
        r = self.deploy(self.sha2, no_creds=True)
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertIn("regional-sync", self.events())

    def test_a_regional_failure_never_fails_a_production_deploy(self):
        (self.home / "sync-fails").write_text("")
        r = self.deploy(self.sha2, no_creds=True)
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertEqual(self.head(), self.sha2)
        self.assertIn("not every regional worker was updated", r.stderr)

    def test_a_failed_deploy_sends_nothing_to_the_workers(self):
        self.api.secrets["SMOKE"] = "fail"
        r = self.deploy(self.sha2)
        self.assertEqual(r.returncode, 1)
        self.assertEqual(self.head(), self.sha1)
        self.assertNotIn("regional-sync", self.events())

    def test_a_healthy_deploy_reloads_and_proves_the_worker_firewall_before_the_workers(self):
        r = self.deploy(self.sha2, no_creds=True)
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        events = self.events()
        self.assertIn("egress-refresh --report primary", events)
        self.assertLess(events.index("egress-refresh --report primary"), events.index("regional-sync"))

    def test_a_failed_firewall_check_never_fails_a_live_release(self):
        (self.home / "egress-fails").write_text("")
        r = self.deploy(self.sha2, no_creds=True)
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertEqual(self.head(), self.sha2)
        self.assertIn("the worker firewall needs attention", r.stderr)
        self.assertIn("regional-sync", self.events())

    def test_a_failed_deploy_does_not_touch_the_worker_firewall(self):
        self.api.secrets["SMOKE"] = "fail"
        self.assertEqual(self.deploy(self.sha2).returncode, 1)
        self.assertFalse(any(e.startswith("egress-refresh") for e in self.events()))

    def test_a_release_lists_hawkeyes_own_addresses_for_tcp_monitors_to_refuse(self):
        (self.home / "ip-addrs").write_text("2: enp1s0    inet 45.77.1.1/23 brd 45.77.1.255 scope global enp1s0\n3: docker0    inet 172.17.0.1/16 scope global docker0\n")
        (self.home / ".hawkeye-regional-links").write_text("eu-central 45.77.9.9 " + "E" * 43 + "=\n")
        r = self.deploy(self.sha2, no_creds=True)
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertEqual(self.settings()["CHECK_DENY_OWN"], "45.77.1.1,45.77.9.9")

    def test_own_addresses_are_worked_out_again_after_a_settings_refresh(self):
        (self.home / "ip-addrs").write_text("2: enp1s0    inet 45.77.1.1/23 scope global enp1s0\n")
        self.assertEqual(self.deploy(self.sha2).returncode, 0)
        self.assertEqual(self.settings()["CHECK_DENY_OWN"], "45.77.1.1")

    def test_launching_a_region_is_a_commit_not_a_setting(self):
        self.assertNotIn("CHECK_REGIONS", self.settings())
        r = self.deploy(self.launch_a_region(), no_creds=True)
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertEqual(self.settings()["CHECK_REGIONS"], "primary:US East,eu-central:Europe")

    def test_regions_stay_when_settings_are_refreshed_from_the_secret_manager(self):
        self.assertEqual(self.deploy(self.launch_a_region()).returncode, 0)
        self.assertEqual(self.settings()["CHECK_REGIONS"], "primary:US East,eu-central:Europe")

    def test_a_settings_refresh_with_no_change_restarts_nothing_even_with_a_region_launched(self):
        self.assertEqual(self.deploy(self.launch_a_region()).returncode, 0)
        before = len(self.docker_calls()); events = len(self.events())
        r = self.deploy("secrets-only")
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertIn("nothing to restart", r.stdout)
        self.assertEqual(len(self.docker_calls()), before)
        self.assertEqual(len(self.events()), events)

    def test_changed_settings_reach_the_workers(self):
        r = self.deploy("secrets-only")
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertEqual(self.events().count("regional-sync"), 1)

    # ---- a normal release ----

    def test_without_credentials_the_existing_settings_are_used_and_only_the_version_changes(self):
        r = self.deploy(self.sha2, no_creds=True)
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertIn("no secret manager configured", r.stdout)
        self.assertEqual(self.head(), self.sha2)
        s = self.settings()
        self.assertEqual((s["OLD"], s["APP_VERSION"]), ("1", self.sha2[:12]))
        self.assertTrue(any("up -d --build" in c for c in self.docker_calls()))

    def test_with_credentials_the_release_runs_on_freshly_fetched_settings(self):
        r = self.deploy(self.sha2)
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        s = self.settings()
        self.assertNotIn("OLD", s, "the old file's own values must not linger")
        self.assertEqual(s["SESSION_SECRET"], REQUIRED["SESSION_SECRET"])
        self.assertEqual(s["APP_VERSION"], self.sha2[:12])
        self.assertEqual(s["APP_VERSION"], self.sha2[:12])
        self.assertIn("BACKUP_BUCKET", fs.parse_env_text((self.home / ".hawkeye-host.env").read_text()))
        self.assertEqual(os.stat(self.env_file).st_mode & 0o777, 0o600)

    def test_the_default_target_is_the_tip_of_origin(self):
        r = self.deploy()
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertEqual(self.head(), self.sha2)

    def test_an_unreachable_secret_manager_does_not_block_a_release(self):
        self.write_creds(INFISICAL_API_URL="http://127.0.0.1:9")
        r = self.deploy(self.sha2)
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertIn("unreachable", r.stderr)
        self.assertEqual(self.settings()["OLD"], "1", "the settings already on the server stay in use")
        self.assertEqual(self.head(), self.sha2)

    def test_unacceptable_settings_stop_the_release_and_the_old_version_stays_live(self):
        del self.api.secrets["SESSION_SECRET"]
        before = self.env_file.read_text()
        r = self.deploy(self.sha2)
        self.assertEqual(r.returncode, 1)
        self.assertIn("SESSION_SECRET is required", r.stderr)
        self.assertEqual(self.head(), self.sha1, "rolled back to the running code")
        self.assertEqual(self.settings()["OLD"], "1")
        self.assertEqual(fs.parse_env_text(before)["SITE_ADDRESS"], self.settings()["SITE_ADDRESS"])

    def test_rejected_credentials_stop_the_release(self):
        self.api.login_status = 401
        r = self.deploy(self.sha2)
        self.assertEqual((r.returncode, self.head()), (1, self.sha1))
        self.assertIn("rejected our credentials", r.stderr)

    def test_a_release_whose_new_settings_make_the_site_unhealthy_rolls_back_code_and_settings(self):
        self.api.secrets["SMOKE"] = "fail"
        r = self.deploy(self.sha2)
        self.assertEqual(r.returncode, 1)
        self.assertEqual(self.head(), self.sha1)
        s = self.settings()
        self.assertNotIn("SMOKE", s, "the settings that were live come back with the code that was live")
        self.assertEqual((s["OLD"], s["APP_VERSION"]), ("1", self.sha1[:12]))
        self.assertIn("rolled back", r.stderr)

    # ---- secrets-only ----

    def test_secrets_only_applies_changed_settings_without_touching_the_code(self):
        r = self.deploy("secrets-only")
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertEqual(self.head(), self.sha1)
        self.assertEqual(self.settings()["SESSION_SECRET"], REQUIRED["SESSION_SECRET"])
        self.assertEqual(self.settings()["APP_VERSION"], self.sha1[:12])
        self.assertTrue(any("up -d" in c and "--build" not in c for c in self.docker_calls()), "restart without a rebuild")

    def test_secrets_only_does_nothing_when_nothing_changed(self):
        self.assertEqual(self.deploy("secrets-only").returncode, 0)
        self.log.unlink()
        r = self.deploy("secrets-only")
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("have not changed", r.stdout)
        self.assertEqual(self.docker_calls(), [])

    def test_secrets_only_can_be_asked_for_over_the_restricted_ssh_key(self):
        r = self.deploy(ssh_command="secrets-only")
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertIn("refreshing settings", r.stdout)

    def test_secrets_only_puts_the_previous_settings_back_if_the_site_goes_unhealthy(self):
        self.assertEqual(self.deploy("secrets-only").returncode, 0)
        good = self.env_file.read_text()
        self.api.secrets["SMOKE"] = "fail"
        r = self.deploy("secrets-only")
        self.assertEqual(r.returncode, 1)
        self.assertEqual(self.env_file.read_text(), good)
        self.assertIn("rolled back", r.stderr)

    def test_secrets_only_fails_loudly_when_it_cannot_refresh(self):
        before = self.env_file.read_text()
        self.write_creds(INFISICAL_API_URL="http://127.0.0.1:9")
        r = self.deploy("secrets-only")
        self.assertEqual(r.returncode, 1)
        self.assertIn("not refreshed", r.stderr)
        self.assertEqual(self.env_file.read_text(), before)

    # ---- input ----

    def test_it_refuses_anything_that_is_not_a_full_sha_or_secrets_only(self):
        for bad in ("main", "abc123", "secrets-only; rm -rf /", self.sha2[:39]):
            r = self.deploy(bad)
            self.assertEqual(r.returncode, 2, bad)
        self.assertEqual(self.deploy(ssh_command="rm -rf /").returncode, 2)

    # ---- regional workers, from the Infrastructure workflow ----

    def test_regions_links_the_workers_and_sends_them_the_running_release_without_deploying(self):
        r = self.deploy(ssh_command="regions eu-central=203.0.113.2,10.66.0.2 us-west=203.0.113.3,10.66.0.3")
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertEqual(self.events(), ["regional-link eu-central=203.0.113.2,10.66.0.2 us-west=203.0.113.3,10.66.0.3", "regional-sync"])
        self.assertEqual((self.head(), self.docker_calls()), (self.sha1, []))

    def test_regions_updates_hawkeyes_own_addresses_and_restarts_what_uses_them(self):
        (self.home / ".hawkeye-regional-links").write_text("eu-central 45.77.9.9 " + "E" * 43 + "=\n")
        r = self.deploy(ssh_command="regions eu-central=45.77.9.9,10.66.0.2")
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertEqual(self.settings()["CHECK_DENY_OWN"], "45.77.9.9")
        self.assertTrue(any("up -d --remove-orphans" in c for c in self.docker_calls()))
        self.assertEqual(self.head(), self.sha1)

    def test_regions_fails_when_a_worker_is_not_linked(self):
        (self.home / "link-fails").write_text("")
        r = self.deploy(ssh_command="regions eu-central=203.0.113.2,10.66.0.2")
        self.assertEqual(r.returncode, 1)
        self.assertIn("regional-sync", self.events())   # the ones that are linked still get the release

    def test_regions_accepts_nothing_but_workers(self):
        for bad in ("regions; rm -rf /", "regions eu-central=203.0.113.2", "regions eu-central=203.0.113.2,10.66.0.2;id", "regions $(id)=1.2.3.4,10.66.0.2"):
            self.assertEqual(self.deploy(ssh_command=bad).returncode, 2, bad)
        self.assertEqual(self.events(), [])

    def test_every_healthy_deploy_checks_the_key_new_workers_will_trust(self):
        self.assertEqual(self.deploy(self.sha2).returncode, 0)
        self.assertIn("regional-link --key", self.events())

    def test_the_backup_runs_when_the_host_settings_exist(self):
        (self.home / ".hawkeye-host.env").write_text("BACKUP_BUCKET=x\n")
        r = self.deploy(self.sha2)
        self.assertEqual(r.returncode, 0, r.stderr + r.stdout)
        self.assertIn("backup-ran", (self.home / "events").read_text())

    def test_without_any_backup_settings_it_warns_but_deploys(self):
        r = self.deploy(self.sha2, no_creds=True)
        self.assertEqual(r.returncode, 0)
        self.assertIn("WITHOUT a backup", r.stderr)


if __name__ == "__main__":
    unittest.main()
