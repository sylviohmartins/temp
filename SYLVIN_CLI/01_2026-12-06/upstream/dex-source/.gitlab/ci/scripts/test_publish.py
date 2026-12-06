"""Testes locais do contrato de publicação, sem acesso ao GitLab real."""

import hashlib
import json
import os
import subprocess
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path


SCRIPT = Path(__file__).with_name("publish.sh")
TAG = "v0.1.0"
API_PREFIX = "/api/v4/projects/42"
PACKAGE_PATH = f"{API_PREFIX}/packages/generic/dex/{TAG}/"
RELEASE_PATH = f"{API_PREFIX}/releases"


class FakeGitLab(BaseHTTPRequestHandler):
    def log_message(self, *_args):
        pass

    def respond(self, code, data=b"{}"):
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def authorized(self):
        if self.headers.get("JOB-TOKEN") == "local-test-token":
            return True
        self.respond(401)
        return False

    def do_GET(self):
        if not self.authorized():
            return
        state = self.server.state
        state["requests"].append(("GET", self.path))
        if state["deny_get"]:
            self.respond(state["deny_get"])
        elif self.path == f"{RELEASE_PATH}/{TAG}":
            self.respond(200 if state["release"] is not None else 404)
        elif self.path.startswith(PACKAGE_PATH):
            name = self.path[len(PACKAGE_PATH):]
            self.respond(200 if name in state["packages"] else 404)
        else:
            self.respond(404)

    def do_PUT(self):
        if not self.authorized():
            return
        state = self.server.state
        state["requests"].append(("PUT", self.path))
        if state["deny_upload"]:
            self.respond(state["deny_upload"])
            return
        if not self.path.startswith(PACKAGE_PATH):
            self.respond(404)
            return
        size = int(self.headers["Content-Length"])
        state["packages"][self.path[len(PACKAGE_PATH):]] = self.rfile.read(size)
        self.respond(201)

    def do_POST(self):
        if not self.authorized():
            return
        state = self.server.state
        state["requests"].append(("POST", self.path))
        if self.path != RELEASE_PATH:
            self.respond(404)
            return
        if state["deny_release"]:
            self.respond(state["deny_release"])
            return
        data = self.rfile.read(int(self.headers["Content-Length"]))
        state["release"] = json.loads(data)
        self.respond(201)


class PublishContractTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name) / "project"
        self.root.mkdir()
        self.remote = Path(self.temp.name) / "remote.git"
        dist = self.root / "dist"
        dist.mkdir()
        (self.root / "VERSION").write_text(f"{TAG}\n", encoding="utf-8")
        names = ["dex_0.1.0_linux_amd64.tar.gz", "dex_0.1.0_linux_arm64.tar.gz"]
        for name in names:
            (dist / name).write_bytes(("archive:" + name).encode("utf-8"))
        checksums = "".join(
            f"{hashlib.sha256((dist / name).read_bytes()).hexdigest()}  {name}\n"
            for name in names
        )
        (dist / "checksums.txt").write_text(checksums, encoding="utf-8")

        self.env = {key: value for key, value in os.environ.items()
                    if not key.startswith(("CI_", "GIT_"))}
        self.env.update({"GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.devnull})
        subprocess.run(["git", "init", "-q", "-b", "main", str(self.root)], env=self.env, check=True)
        subprocess.run(["git", "init", "-q", "--bare", str(self.remote)], env=self.env, check=True)
        self.git("config", "user.name", "Dex CI")
        self.git("config", "user.email", "ci@example.test")
        self.git("add", "VERSION")
        self.git("commit", "-q", "-m", "test: primeira versão")
        self.git("remote", "add", "origin", str(self.remote))
        self.git("push", "-q", "-u", "origin", "main")
        self.git("tag", TAG)
        self.sha = self.git("rev-parse", "HEAD")

        self.state = {
            "requests": [],
            "packages": {},
            "release": None,
            "deny_get": None,
            "deny_upload": None,
            "deny_release": None,
        }
        self.server = ThreadingHTTPServer(("127.0.0.1", 0), FakeGitLab)
        self.server.state = self.state
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()
        self.addCleanup(self.close_server)

    def git(self, *args):
        result = subprocess.run(
            ["git", *args],
            cwd=self.root,
            env=self.env,
            capture_output=True,
            text=True,
            check=True,
            timeout=10,
        )
        return result.stdout.strip()

    def close_server(self):
        self.server.shutdown()
        self.thread.join(timeout=5)
        self.server.server_close()

    def run_publish(self, **env_overrides):
        environment = {
            **self.env,
            "CI_JOB_TOKEN": "local-test-token",
            "CI_API_V4_URL": f"http://127.0.0.1:{self.server.server_port}/api/v4",
            "CI_PROJECT_ID": "42",
            "CI_PROJECT_URL": "https://gitlab.example.test/group/dex",
            "CI_COMMIT_TAG": TAG,
            "CI_COMMIT_SHA": self.sha,
            "CI_DEFAULT_BRANCH": "main",
            "CI_COMMIT_REF_PROTECTED": "true",
            "NO_PROXY": "127.0.0.1,localhost",
            "no_proxy": "127.0.0.1,localhost",
        }
        environment.update(env_overrides)
        return subprocess.run(
            ["sh", str(SCRIPT)],
            cwd=self.root,
            env=environment,
            capture_output=True,
            text=True,
            check=False,
            timeout=20,
        )

    def test_uploads_archives_and_creates_release_with_links(self):
        result = self.run_publish()
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertEqual(len(self.state["packages"]), 3)
        self.assertIn("checksums.txt", self.state["packages"])
        release = self.state["release"]
        self.assertEqual(release["tag_name"], TAG)
        self.assertEqual(len(release["assets"]["links"]), 3)
        for link in release["assets"]["links"]:
            self.assertEqual(link["link_type"], "package")
            self.assertEqual(
                link["url"],
                f"http://127.0.0.1:{self.server.server_port}{PACKAGE_PATH}{link['name']}",
            )
            self.assertIn(link["name"], self.state["packages"])

    def test_existing_release_blocks_uploads(self):
        self.state["release"] = {"tag_name": TAG}
        result = self.run_publish()
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(self.state["packages"], {})

    def test_existing_package_blocks_before_uploads(self):
        self.state["packages"]["dex_0.1.0_linux_amd64.tar.gz"] = b"existing"
        result = self.run_publish()
        self.assertNotEqual(result.returncode, 0)
        self.assertIsNone(self.state["release"])
        self.assertEqual(len(self.state["packages"]), 1)

    def test_unauthorized_read_blocks_without_uploads(self):
        self.state["deny_get"] = 403
        result = self.run_publish()
        self.assertNotEqual(result.returncode, 0)
        self.assertFalse(any(method == "PUT" for method, _ in self.state["requests"]))

    def test_unprotected_ref_is_rejected_before_request(self):
        result = self.run_publish(CI_COMMIT_REF_PROTECTED="false")
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(self.state["requests"], [])

    def test_tag_different_from_version_is_rejected(self):
        result = self.run_publish(CI_COMMIT_TAG="v0.1.1")
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(self.state["requests"], [])

    def test_invalid_checksum_is_rejected(self):
        (self.root / "dist" / "dex_0.1.0_linux_amd64.tar.gz").write_bytes(b"tampered")
        result = self.run_publish()
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(self.state["requests"], [])

    def test_package_upload_failure_prevents_release_creation(self):
        self.state["deny_upload"] = 500
        result = self.run_publish()
        self.assertNotEqual(result.returncode, 0)
        self.assertIsNone(self.state["release"])

    def test_release_api_failure_is_reported(self):
        self.state["deny_release"] = 403
        result = self.run_publish()
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(len(self.state["packages"]), 3)
        self.assertIsNone(self.state["release"])

    def test_tag_on_unmerged_feature_commit_is_rejected(self):
        self.git("switch", "-q", "-c", "feature/release")
        (self.root / "feature.txt").write_text("não integrado", encoding="utf-8")
        self.git("add", "feature.txt")
        self.git("commit", "-q", "-m", "feat: alteração não integrada")
        self.git("tag", "-f", TAG)
        result = self.run_publish(CI_COMMIT_SHA=self.git("rev-parse", "HEAD"))
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("não aponta para um commit integrado", result.stderr)
        self.assertEqual(self.state["requests"], [])

    def test_tag_not_matching_pipeline_commit_is_rejected(self):
        (self.root / "followup.txt").write_text("alteração", encoding="utf-8")
        self.git("add", "followup.txt")
        self.git("commit", "-q", "-m", "feat: alteração posterior")
        self.git("push", "-q", "origin", "main")
        result = self.run_publish(CI_COMMIT_SHA=self.git("rev-parse", "HEAD"))
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("não aponta para o commit", result.stderr)
        self.assertEqual(self.state["requests"], [])

    def test_commit_not_matching_checkout_is_rejected(self):
        result = self.run_publish(CI_COMMIT_SHA="0" * 40)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("checkout difere", result.stderr)
        self.assertEqual(self.state["requests"], [])

    def test_default_branch_absent_in_remote_is_rejected(self):
        result = self.run_publish(CI_DEFAULT_BRANCH="missing")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("não foi possível consultar", result.stderr)
        self.assertEqual(self.state["requests"], [])

    def test_missing_origin_is_rejected(self):
        self.git("remote", "remove", "origin")
        result = self.run_publish()
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(self.state["requests"], [])

    def test_tag_in_previous_commit_on_main_is_accepted(self):
        (self.root / "later.txt").write_text("integração posterior", encoding="utf-8")
        self.git("add", "later.txt")
        self.git("commit", "-q", "-m", "docs: documentação posterior")
        self.git("push", "-q", "origin", "main")
        self.git("checkout", "-q", "--detach", TAG)
        result = self.run_publish()
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertEqual(len(self.state["packages"]), 3)
        self.assertIsNotNone(self.state["release"])


if __name__ == "__main__":
    unittest.main()
