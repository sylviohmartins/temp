"""Contratos dos badges, sem credenciais ou acesso ao GitLab real."""
import hashlib
import importlib.util
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import Mock, patch
from urllib.error import HTTPError
from urllib.parse import parse_qs, urlsplit


spec = importlib.util.spec_from_file_location("update_badge", Path(__file__).with_name("update-badge.py"))
badges = importlib.util.module_from_spec(spec)
spec.loader.exec_module(badges)


class BadgeTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.project = "https://gitlab.example.test/team/dex"
        self.env = {
            "DEX_BADGES_MODE": "update", "GITLAB_CI": "true", "CI_RUNNER_ID": "1",
            "CI_JOB_TOKEN": "fake-token", "CI_JOB_NAME": "test:integration",
            "CI_JOB_STATUS": "success", "CI_COMMIT_REF_PROTECTED": "true",
            "CI_DEFAULT_BRANCH": "main", "CI_COMMIT_BRANCH": "main",
            "CI_PIPELINE_SOURCE": "push", "CI_PROJECT_ID": "42", "CI_PIPELINE_ID": "123",
            "CI_SERVER_URL": "https://gitlab.example.test",
            "CI_API_V4_URL": "https://gitlab.example.test/api/v4",
            "CI_PROJECT_URL": self.project, "CI_PIPELINE_URL": self.project + "/-/pipelines/123",
        }
        self.badge = {"id": 7, "name": "Tests", "kind": "project",
                      "link_url": self.project + "/-/pipelines", "image_url": "pending"}
        self.request = Mock(return_value=[self.badge])
        self.write("unit/junit.xml", '<testsuites tests="2"><testsuite tests="2"><testcase name="a"/><testcase name="b"><skipped/></testcase></testsuite></testsuites>')
        self.write("integration/junit.xml", '<testsuites tests="1"><testsuite tests="1"><testcase name="c"/></testsuite></testsuites>')

    def write(self, name, content):
        path = self.root / "reports/test" / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")
        return path

    def mutation(self, score=100, total=9, state="completed", exit_code=0, mode="full"):
        raw = json.dumps({"test_efficacy": score, "mutants_total": total})
        directory = "mutation" if mode == "full" else "mutation/changed"
        self.write(f"{directory}/gremlins.json", raw)
        self.write(f"{directory}/metadata.json", json.dumps({
            "schema_version": 1, "scope": {"mode": mode},
            "execution": {"state": state, "exit_code": exit_code},
            "profile_digest": hashlib.sha256(raw.encode()).hexdigest(),
        }))
        self.env["DEX_MUTATION_MODE"] = mode
        self.env["CI_JOB_NAME"] = "test:mutation"
        self.badge["name"] = "Mutation"

    def run_update(self, kind="tests"):
        return badges.update(kind, self.root, self.env, self.request)

    def test_counts_both_suites_including_skipped(self):
        self.assertEqual(badges.metric("tests", self.root), ("tests", "3", "007d9c"))

    def test_missing_junit_preserves_badge(self):
        (self.root / "reports/test/unit/junit.xml").unlink()
        with self.assertRaises(OSError):
            self.run_update()
        self.request.assert_not_called()

    def test_invalid_or_failed_junit_preserves_badge(self):
        for xml in ('<bad/>', '<testsuite tests="3"><testcase/></testsuite>',
                    '<testsuite tests="1"><testcase><failure/></testcase></testsuite>',
                    '<testsuite tests="1" errors="1"><testcase/></testsuite>'):
            with self.subTest(xml=xml):
                self.write("unit/junit.xml", xml)
                with self.assertRaises(ValueError):
                    self.run_update()
        self.request.assert_not_called()

    def test_mutation_score_and_colors(self):
        for score, color in ((100, "44cc11"), (90, "44cc11"), (89.9, "97ca00"), (85, "97ca00"), (80, "97ca00"), (79.9, "dfb317"), (60, "dfb317"), (59.9, "e05d44"), (0, "e05d44")):
            with self.subTest(score=score):
                self.mutation(score)
                self.assertEqual(badges.metric("mutation", self.root), ("mutation", f"{score:g}%", color))

    def test_mutation_incomplete_or_no_mutants_preserves_badge(self):
        for state, code, total in (("no_candidates", 0, 9), ("no_mutants", 0, 0), ("failed", 1, 9), ("interrupted", 143, 9), ("completed", 0, 0)):
            with self.subTest(state=state):
                self.mutation(total=total, state=state, exit_code=code)
                with self.assertRaises(ValueError):
                    self.run_update("mutation")
        self.request.assert_not_called()

    def test_mutation_digest_and_score_validated(self):
        self.mutation(score=101)
        with self.assertRaises(ValueError):
            self.run_update("mutation")
        self.mutation()
        self.write("mutation/gremlins.json", '{"test_efficacy":99,"mutants_total":9}')
        with self.assertRaises(ValueError):
            self.run_update("mutation")
        self.request.assert_not_called()

    def test_noneligible_contexts_never_access_api(self):
        for key, value in (("DEX_BADGES_MODE", "off"), ("CI_RUNNER_ID", ""),
                           ("GITLAB_CI_LOCAL", "true"), ("DEX_MUTATION_LOCAL_WORKTREE", "1"),
                           ("CI_JOB_TOKEN", ""), ("CI_COMMIT_BRANCH", "feature"),
                           ("CI_PIPELINE_SOURCE", "merge_request_event"),
                           ("CI_JOB_STATUS", "failed"), ("CI_COMMIT_REF_PROTECTED", "false"),
                           ("CI_COMMIT_TAG", "v1.0.0"), ("CI_JOB_NAME", "test:unit")):
            with self.subTest(key=key):
                with patch.dict(self.env, {key: value}):
                    self.assertIn("Ignorado", self.run_update())
        self.request.assert_not_called()

    def test_verify_mode_never_writes(self):
        self.env["DEX_BADGES_MODE"] = "verify"
        self.assertIn("Verificado", self.run_update())
        self.request.assert_called_once_with(
            self.env["CI_API_V4_URL"] + "/projects/42/badges?name=Tests", "fake-token")

    def test_updates_only_named_project_badge(self):
        self.request.return_value = [dict(self.badge, kind="group", id=8), self.badge]
        self.assertIn("Atualizado", self.run_update())
        url, token, payload = self.request.call_args.args
        self.assertTrue(url.endswith("/badges/7"))
        self.assertEqual(token, "fake-token")
        self.assertEqual(payload["link_url"], self.env["CI_PIPELINE_URL"])
        query = parse_qs(urlsplit(payload["image_url"]).query)
        self.assertEqual(query["value_text"], ["3"])
        self.assertEqual(query["key_text"], ["tests"])

    def test_missing_or_duplicate_project_badge_blocks(self):
        for entries in ([], [dict(self.badge, kind="group")], [self.badge, dict(self.badge, id=8)]):
            with self.subTest(entries=entries):
                self.request.reset_mock()
                self.request.return_value = entries
                with self.assertRaises(ValueError):
                    self.run_update()
                self.request.assert_called_once()

    def test_older_pipeline_never_overwrites_newer(self):
        self.badge["rendered_link_url"] = self.project + "/-/pipelines/124"
        self.assertIn("mais recente", self.run_update())
        self.request.assert_called_once()

    def test_repeated_update_is_idempotent(self):
        self.run_update()
        self.badge.update(self.request.call_args.args[2])
        self.request.reset_mock()
        self.assertIn("Sem alteração", self.run_update())
        self.request.assert_called_once()

    def test_foreign_api_or_badge_link_rejected(self):
        with patch.dict(self.env, {"CI_API_V4_URL": "https://other.example.test/api/v4"}):
            with self.assertRaises(ValueError):
                self.run_update()
        self.request.assert_not_called()
        self.badge["link_url"] = "https://other.example.test/-/pipelines/1"
        with self.assertRaises(ValueError):
            self.run_update()
        self.request.assert_called_once()

    def test_authentication_error_never_attempts_write(self):
        error = HTTPError("https://gitlab.example.test", 403, "Forbidden", {}, None)
        self.addCleanup(error.close)
        self.request.side_effect = error
        with self.assertRaises(HTTPError):
            self.run_update()
        self.request.assert_called_once()

    def test_mutation_updates_its_own_badge(self):
        self.mutation(score=85)
        self.run_update("mutation")
        self.assertTrue(self.request.call_args_list[0].args[0].endswith("?name=Mutation"))
        query = parse_qs(urlsplit(self.request.call_args.args[2]["image_url"]).query)
        self.assertEqual(query["key_text"], ["mutation"])
        self.assertEqual(query["value_color"], ["97ca00"])
        self.assertEqual(query["value_text"], ["85%"])

    def test_full_mutation_publishes_global_score(self):
        self.mutation(score=100, mode="full")
        self.env["CI_PIPELINE_SOURCE"] = "web"
        self.assertIn("Atualizado", self.run_update("mutation"))
        query = parse_qs(urlsplit(self.request.call_args.args[2]["image_url"]).query)
        self.assertEqual(query["key_text"], ["mutation"])
        self.assertEqual(query["value_text"], ["100%"])
        self.assertEqual(query["value_color"], ["44cc11"])

    def test_changed_never_publishes_global_badge(self):
        self.mutation(mode="changed")
        for label in ("mutation", "mutation+full", "mutation+delta"):
            with self.subTest(label=label):
                self.badge.update({
                    "link_url": self.project + "/-/pipelines/100",
                    "image_url": self.project + "/-/badges/custom.svg?key_text=" + label + "&value_text=85%25",
                })
                self.assertIn("Ignorado", self.run_update("mutation"))
        self.request.assert_not_called()

    def test_disabled_or_missing_mode_never_publishes_global_badge(self):
        self.mutation()
        for mode in ("off", "invalid", ""):
            with self.subTest(mode=mode):
                self.env["DEX_MUTATION_MODE"] = mode
                self.assertIn("Ignorado", self.run_update("mutation"))
        del self.env["DEX_MUTATION_MODE"]
        self.assertIn("Ignorado", self.run_update("mutation"))
        self.request.assert_not_called()

    def test_full_replaces_older_delta(self):
        self.mutation(mode="full")
        self.badge.update({
            "link_url": self.project + "/-/pipelines/100",
            "image_url": self.project + "/-/badges/custom.svg?key_text=mutation+delta&value_text=100%25",
        })
        self.assertIn("Atualizado", self.run_update("mutation"))

    def test_older_full_preserves_newer_result(self):
        self.mutation(mode="full")
        self.badge["link_url"] = self.project + "/-/pipelines/124"
        self.assertIn("mais recente", self.run_update("mutation"))
        self.request.assert_called_once()

    def test_full_requires_matching_complete_report(self):
        self.mutation(mode="changed")
        self.env["DEX_MUTATION_MODE"] = "full"
        with self.assertRaises(OSError):
            self.run_update("mutation")
        self.mutation(mode="full", state="timed_out")
        with self.assertRaises(ValueError):
            self.run_update("mutation")
        self.request.assert_not_called()

    def test_web_does_not_publish_changed_or_tests(self):
        self.env["CI_PIPELINE_SOURCE"] = "web"
        self.assertIn("Ignorado", self.run_update())
        self.mutation(mode="changed")
        self.assertIn("Ignorado", self.run_update("mutation"))
        self.request.assert_not_called()

    def test_job_token_transport_and_redirects(self):
        with patch.object(badges, "build_opener") as opener:
            response = opener.return_value.open.return_value.__enter__.return_value
            response.read.return_value = b'{}'
            badges.request_json(self.env["CI_API_V4_URL"], "fake-token", {"image_url": "example"})
            request = opener.return_value.open.call_args.args[0]
            self.assertEqual(request.get_method(), "PUT")
            self.assertEqual(request.get_header("Job-token"), "fake-token")
            self.assertIsInstance(opener.call_args.args[0], badges.NoRedirect)
            self.assertIsNone(badges.NoRedirect().redirect_request(None, None, 302, "", {}, "https://other.example.test"))
