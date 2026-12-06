"""Verifica a análise única, a publicação e o contrato do gate de qualidade."""

import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[3]
ARTIFACTS = ("lint.json", "lint.txt", "lint.stderr.txt", "lint.html", "gl-code-quality-report.json", "status.txt")


class LintContractTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        scripts = self.root / "scripts"
        scripts.mkdir()
        for name in ("lint.sh", "lint-report.sh", "quality-code.sh"):
            shutil.copyfile(ROOT / "scripts" / name, scripts / name)
        self.output = self.root / "reports/quality/lint"
        self.output.mkdir(parents=True)
        bin_dir = self.root / "bin"
        bin_dir.mkdir()
        self.stub(bin_dir, "golangci-lint", """#!/bin/sh
printf 'lint: %s\\n' "$*"
case "$1" in
  config) exit "${CONFIG_EXIT:-0}" ;;
  run)
    for arg in "$@"; do
      case "$arg" in
        --output.json.path=*) printf '%s' "${PROFILE:-native}" > "${arg#*=}" ;;
      esac
    done
    printf 'diagnóstico da ferramenta\\n' >&2
    exit "${LINT_EXIT:-0}" ;;
  *) exit 99 ;;
esac
""")
        self.stub(bin_dir, "go", """#!/bin/sh
if [ "$1" = run ] && [ "$2" = ./cmd/lintreport ]; then
  printf 'gerador: %s\\n' "$*"
  shift 2
  while [ "$#" -gt 0 ]; do
    case "$1" in
      -output-dir) stage=$2 ;;
      -expect) expect=$2 ;;
    esac
    shift 2
  done
  printf 'html %s' "$expect" > "$stage/lint.html"
  if [ "${REPORT_EXIT:-0}" -ne 0 ]; then exit "$REPORT_EXIT"; fi
  printf '[]' > "$stage/gl-code-quality-report.json"
else
  printf 'preflight: %s\\n' "$*"
  exit "${PREFLIGHT_EXIT:-0}"
fi
""")
        self.stub(bin_dir, "gofmt", '#!/bin/sh\nprintf "%s" "${UNFORMATTED:-}"\nexit "${GOFMT_EXIT:-0}"\n')
        self.stub(bin_dir, "git", '#!/bin/sh\necho "Git não deve ser chamado" >&2\nexit 99\n')
        self.env = {
            key: value for key, value in os.environ.items()
            if not key.startswith(("CI_", "GIT_"))
            and key not in ("CONFIG_EXIT", "LINT_EXIT", "REPORT_EXIT", "PROFILE", "PREFLIGHT_EXIT", "UNFORMATTED", "GOFMT_EXIT")
        }
        self.env["PATH"] = str(bin_dir) + os.pathsep + self.env["PATH"]

    @staticmethod
    def stub(directory, name, body):
        path = directory / name
        path.write_text(body, encoding="utf-8")
        path.chmod(0o755)

    def run_lint(self, script="lint.sh", **context):
        return subprocess.run(
            ["sh", f"scripts/{script}"], cwd=self.root,
            env={**self.env, **context},
            capture_output=True, text=True,
        )

    def seed_reports(self):
        for name in ARTIFACTS:
            (self.output / name).write_text("stale", encoding="utf-8")

    def state(self):
        return dict(line.split("=", 1) for line in (self.output / "status.txt").read_text().splitlines())

    def assert_no_derived(self):
        for name in ("lint.html", "gl-code-quality-report.json"):
            self.assertFalse((self.output / name).exists(), name)
        self.assertEqual(list(self.output.glob(".stage.*")), [])

    def assert_global(self, result, code=0):
        self.assertEqual(result.returncode, code, result.stderr)
        runs = [line for line in result.stdout.splitlines() if line.startswith("lint: run ")]
        self.assertEqual(runs, [
            "lint: run --config .golangci.yml --output.text.path=stdout --output.json.path=reports/quality/lint/lint.json ./...",
        ])
        self.assertEqual(result.stdout.count("lint: config verify"), 1)
        self.assertEqual(result.stdout.count("gerador:"), 1)
        self.assertIn("diagnóstico da ferramenta", result.stderr)
        self.assertEqual((self.output / "lint.json").read_text(), "native")
        self.assertEqual(json.loads((self.output / "gl-code-quality-report.json").read_text()), [])
        self.assertEqual(list(self.output.glob(".stage.*")), [])
        self.assertEqual(self.state()["state"], "clean" if code == 0 else "violations")
        self.assertEqual(self.state()["exit_code"], str(code))

    def test_local_without_git(self):
        self.seed_reports()
        self.assert_global(self.run_lint())

    def test_all_selected_ci_contexts_use_global_scope(self):
        for context in (
            {"CI_PIPELINE_SOURCE": "merge_request_event"},
            {"CI_PIPELINE_SOURCE": "push", "CI_COMMIT_BRANCH": "feature/1-example"},
            {"CI_PIPELINE_SOURCE": "push", "CI_COMMIT_BRANCH": "milestone/24-example"},
            {"CI_PIPELINE_SOURCE": "push", "CI_COMMIT_BRANCH": "release/v0.2.0"},
            {"CI_PIPELINE_SOURCE": "push", "CI_COMMIT_BRANCH": "main"},
            {"CI_PIPELINE_SOURCE": "push", "CI_COMMIT_TAG": "v0.2.0"},
            {"CI_PIPELINE_SOURCE": "schedule", "CI_COMMIT_BRANCH": "main"},
            {"CI_PIPELINE_SOURCE": "web", "CI_COMMIT_BRANCH": "main"},
        ):
            with self.subTest(context=context):
                self.assert_global(self.run_lint(**context))

    def test_new_source_requires_no_git_staging(self):
        source = self.root / "new.go"
        source.write_text("package example\n", encoding="utf-8")
        self.assert_global(self.run_lint())
        self.assertEqual(source.read_text(encoding="utf-8"), "package example\n")

    def test_invalid_config_removes_stale_reports(self):
        self.seed_reports()
        result = self.run_lint(CONFIG_EXIT="2")
        self.assertEqual(result.returncode, 2)
        self.assertEqual(result.stdout.splitlines(), ["lint: config verify"])
        self.assertEqual(self.state()["stage"], "config")
        self.assertEqual(self.state()["state"], "failed")
        self.assertFalse((self.output / "lint.json").exists())
        self.assert_no_derived()

    def test_violations_preserve_reports_and_exit(self):
        self.assert_global(self.run_lint(LINT_EXIT="1"), 1)
        self.assertIn("violations", (self.output / "lint.html").read_text())

    def test_analysis_failure_preserves_raw_diagnostics(self):
        self.seed_reports()
        result = self.run_lint(LINT_EXIT="3")
        self.assertEqual(result.returncode, 3)
        self.assertNotIn("gerador:", result.stdout)
        self.assertEqual(self.state()["stage"], "analysis")
        self.assertEqual(self.state()["analysis_exit"], "3")
        self.assertTrue((self.output / "lint.json").exists())
        self.assert_no_derived()

    def test_report_failure_removes_partial_outputs_and_preserves_lint_code(self):
        for lint_code in ("0", "1"):
            with self.subTest(lint_code=lint_code):
                self.seed_reports()
                result = self.run_lint(LINT_EXIT=lint_code, REPORT_EXIT="7")
                self.assertEqual(result.returncode, 7 if lint_code == "0" else 1)
                self.assertEqual(self.state()["stage"], "report")
                self.assertEqual(self.state()["report_exit"], "7")
                self.assertEqual(self.state()["analysis_exit"], lint_code)
                self.assertEqual((self.output / "lint.json").read_text(), "native")
                self.assert_no_derived()

    def test_preflight_failure_invalidates_previous_results(self):
        for context, code in (({"UNFORMATTED": "a.go"}, 1), ({"PREFLIGHT_EXIT": "4"}, 4), ({"GOFMT_EXIT": "2"}, 2)):
            with self.subTest(context=context):
                self.seed_reports()
                result = self.run_lint(script="quality-code.sh", **context)
                self.assertEqual(result.returncode, code)
                self.assertNotIn("lint:", result.stdout)
                self.assertEqual(self.state()["stage"], "preflight")
                self.assertEqual(self.state()["state"], "failed")
                self.assertFalse((self.output / "lint.json").exists())
                self.assert_no_derived()

    def test_quality_gate_uses_same_analysis(self):
        self.assert_global(self.run_lint(script="quality-code.sh"))

    def test_report_directory_symlink_is_rejected(self):
        self.output.rmdir()
        outside = self.root / "outside"
        outside.mkdir()
        marker = outside / "lint.json"
        marker.write_text("preservado")
        self.output.symlink_to(outside, target_is_directory=True)
        result = self.run_lint()
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(marker.read_text(), "preservado")


if __name__ == "__main__":
    unittest.main()
