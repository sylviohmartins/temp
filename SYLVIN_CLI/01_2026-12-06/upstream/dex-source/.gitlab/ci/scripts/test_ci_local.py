"""Garante que o executor local encaminhe jobs sem permitir publicação real."""

import os
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
SCRIPT = ROOT / "scripts" / "ci-local.sh"


class LocalGitLabTests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.directory = Path(self.temporary.name)
        stub = self.directory / "gitlab-ci-local"
        stub.write_text('#!/bin/sh\nprintf "%s\\n" "$@"\n', encoding="utf-8")
        stub.chmod(0o755)

    def call(self, *arguments, cwd=None):
        env = {key: value for key, value in os.environ.items()
               if not key.startswith(("CI_", "GIT_", "DEX_MUTATION_"))}
        env.update({"PATH": f"{self.directory}:{env.get('PATH', '')}",
                    "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.devnull})
        return subprocess.run(
            ["sh", str(SCRIPT), *arguments],
            env=env,
            cwd=cwd,
            capture_output=True,
            text=True,
            check=False,
            timeout=5,
        )

    def test_known_job_forwards_options_and_ignores_change_rules(self):
        result = self.call("quality:code", "--verbose")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(
            result.stdout.splitlines(),
            ["quality:code", "--no-evaluate-rule-changes", "--verbose"],
        )

    def test_mutation_with_explicit_options_requires_git_context(self):
        # Cenário: Não executa mutation se o usuário informa evento incompleto
        result = self.call("test:mutation", "--variable", "CI_PIPELINE_SOURCE=push")
        self.assertEqual(result.returncode, 2)
        self.assertIn("branch padrão", result.stderr)
        self.assertEqual(result.stdout, "")

    def test_quality_ci_simulates_release_mr_and_tag(self):
        repo = self.directory / "repo"
        repo.mkdir()
        env = {key: value for key, value in os.environ.items()
               if not key.startswith("GIT_")}
        env.update({"GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.devnull,
                    "GIT_AUTHOR_NAME": "Dex Test", "GIT_AUTHOR_EMAIL": "test@example.invalid",
                    "GIT_COMMITTER_NAME": "Dex Test", "GIT_COMMITTER_EMAIL": "test@example.invalid"})
        for args in (
            ("init", "-q", "-b", "main"),
            ("commit", "-q", "--allow-empty", "-m", "base"),
            ("update-ref", "refs/remotes/origin/main", "HEAD"),
            ("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main"),
            ("update-ref", "refs/remotes/origin/release/v0.1.1", "HEAD"),
            ("switch", "-q", "-c", "chore/88-preparacao-v0-1-1"),
            ("config", "--local", "branch.chore/88-preparacao-v0-1-1.dex-target", "release/v0.1.1"),
        ):
            subprocess.run(["git", *args], cwd=repo, env=env, check=True, capture_output=True)
        (repo / "VERSION").write_text("v0.1.1\n", encoding="utf-8")

        result = self.call("quality:ci", cwd=repo)
        self.assertEqual(result.returncode, 0, result.stderr)
        lines = result.stdout.splitlines()
        self.assertEqual(lines.count("quality:ci"), 2)
        for variable in (
            "CI_PIPELINE_SOURCE=merge_request_event",
            "CI_MERGE_REQUEST_SOURCE_BRANCH_NAME=chore/88-preparacao-v0-1-1",
            "CI_MERGE_REQUEST_TARGET_BRANCH_NAME=release/v0.1.1",
            "CI_MERGE_REQUEST_TARGET_BRANCH_PROTECTED=true",
            "CI_MERGE_REQUEST_SOURCE_BRANCH_PROTECTED=false",
            "CI_MERGE_REQUEST_SQUASH_ON_MERGE=true",
            "CI_PIPELINE_SOURCE=push", "CI_COMMIT_TAG=v0.1.1",
            "CI_COMMIT_BRANCH=", "CI_COMMIT_REF_PROTECTED=true",
        ):
            self.assertIn(variable, lines)

    def test_list_forwards_list_options(self):
        result = self.call("list")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(
            result.stdout.splitlines(),
            ["--list-all", "--no-evaluate-rule-changes"],
        )

    def test_help_does_not_run_external_commands(self):
        result = self.call("--help")
        self.assertEqual(result.returncode, 0)
        self.assertIn("Uso:", result.stdout)

    def test_publish_is_blocked(self):
        result = self.call("release:publish")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("bloqueada", result.stderr)
        self.assertEqual(result.stdout, "")

    def test_unknown_job_is_blocked(self):
        result = self.call("deploy:production")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("não autorizado", result.stderr)


if __name__ == "__main__":
    unittest.main()
