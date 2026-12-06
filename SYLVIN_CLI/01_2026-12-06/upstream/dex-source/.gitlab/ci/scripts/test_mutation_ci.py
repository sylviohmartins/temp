"""Testa a seleção de escopos da CI sem executar o motor de mutação."""

import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch


ROOT = Path(__file__).resolve().parents[3]
SOURCE = ROOT / "scripts" / "test-mutation-ci.sh"


def isolated_env():
    return {
        **{key: value for key, value in os.environ.items()
           if not key.startswith(("CI_", "GIT_", "DEX_MUTATION_"))},
        "GIT_CONFIG_NOSYSTEM": "1",
        "GIT_CONFIG_GLOBAL": os.devnull,
    }


class MutationCITests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        self.repo = self.root / "repo"
        self.repo.mkdir()
        scripts = self.repo / "scripts"
        scripts.mkdir()
        shutil.copyfile(SOURCE, scripts / "test-mutation-ci.sh")

        (scripts / "test-mutation.sh").write_text(
            '#!/bin/bash\n'
            'printf "%s\\n" "$@" > "$TEST_RECORD"\n'
            'printf "%s,%s\\n" "$DEX_MUTATION_PRODUCTION_ONLY" '
            '"$DEX_MUTATION_COMMITTED_ONLY" >> "$TEST_RECORD"\n'
            'printf "%s" "${DEX_MUTATION_PACKAGE_DIR:-}" > "${TEST_RECORD%/*}/package.txt"\n'
            'mkdir -p reports/test/mutation/changed\n'
            'printf "<!doctype html>teste" > reports/test/mutation/changed/mutation.html\n'
            'printf "<!doctype html>teste" > reports/test/mutation.html\n',
            encoding="utf-8",
        )
        self.bin = self.root / "bin"
        self.bin.mkdir()
        (self.bin / "go").write_text(
            '#!/bin/sh\n'
            'case "$1" in\n'
            '  env) printf "%s\\n" "$TEST_GOPATH";;\n'
            '  version) printf "\\tmod\\tgithub.com/go-gremlins/gremlins\\tv0.6.0\\n";;\n'
            '  *) exit 93;;\n'
            'esac\n',
            encoding="utf-8",
        )
        (self.bin / "go").chmod(0o755)
        self.gopath = self.root / "gopath"
        (self.gopath / "bin").mkdir(parents=True)
        (self.gopath / "bin" / "gremlins").write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
        (self.gopath / "bin" / "gremlins").chmod(0o755)
        self.record = self.root / "record.txt"

        self.git("init", "-q", "-b", "main")
        self.git("config", "user.name", "Dex CI")
        self.git("config", "user.email", "ci@example.invalid")
        (self.repo / "main.go").write_text("package main\n", encoding="utf-8")
        (self.repo / ".gitignore").write_text("reports/\n", encoding="utf-8")
        (self.repo / "internal" / "example").mkdir(parents=True)
        (self.repo / "internal" / "example" / "logic.go").write_text(
            "package example\n", encoding="utf-8"
        )
        self.git("add", ".")
        self.git("commit", "-q", "-m", "base")
        self.base = self.git("rev-parse", "HEAD")

    def git(self, *args):
        result = subprocess.run(
            ["git", *args],
            cwd=self.repo,
            env=isolated_env(),
            capture_output=True,
            text=True,
            check=True,
            timeout=10,
        )
        return result.stdout.strip()

    def commit(self, path, text):
        file = self.repo / path
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_text(text, encoding="utf-8")
        self.git("add", path)
        self.git("commit", "-q", "-m", "alteração de teste")

    def run_ci(self, entrypoint="scripts/test-mutation-ci.sh", **overrides):
        env = {
            **isolated_env(),
            "PATH": f"{self.bin}:{os.environ.get('PATH', '')}",
            "TEST_GOPATH": str(self.gopath),
            "TEST_RECORD": str(self.record),
            "DEX_MUTATION_MODE": "changed",
            "CI_PIPELINE_SOURCE": "merge_request_event",
            "CI_MERGE_REQUEST_EVENT_TYPE": "detached",
            "CI_MERGE_REQUEST_DIFF_BASE_SHA": self.base,
            "CI_COMMIT_BEFORE_SHA": self.base,
            "CI_DEFAULT_BRANCH": "main",
            "CI_COMMIT_BRANCH": "feature",
            "CI_COMMIT_SHA": self.git("rev-parse", "HEAD"),
            **overrides,
        }
        return subprocess.run(
            ["bash", entrypoint, *(["--ci"] if entrypoint.endswith("test-mutation.sh") else [])],
            cwd=self.repo,
            env=env,
            capture_output=True,
            text=True,
            timeout=15,
            check=False,
        )

    def run_local_job(self, local_worktree=False, **variables):
        # Simula apenas o encaminhamento do GitLab CI Local, sem Docker.
        shutil.copyfile(ROOT / "scripts" / "ci-local.sh", self.repo / "scripts" / "ci-local.sh")
        executor = self.bin / "gitlab-ci-local"
        executor.write_text('#!/bin/sh\nprintf "%s\\n" "$@"\n', encoding="utf-8")
        executor.chmod(0o755)
        values = {
            "CI_PIPELINE_SOURCE": "merge_request_event",
            "CI_MERGE_REQUEST_EVENT_TYPE": "detached",
            "CI_MERGE_REQUEST_DIFF_BASE_SHA": self.base,
            "CI_COMMIT_SHA": self.git("rev-parse", "HEAD"),
            **variables,
        }
        args = ([] if local_worktree else
                [argument for key, value in values.items() for argument in ("--variable", f"{key}={value}")])
        return subprocess.run(
            ["sh", "scripts/ci-local.sh", "test:mutation", *args],
            cwd=self.repo,
            env={**isolated_env(), "PATH": f"{self.bin}:{os.environ.get('PATH', '')}"},
            capture_output=True,
            text=True,
            timeout=10,
            check=False,
        )

    def test_local_preflight_accepts_large_delta(self):
        # Cenário: Encaminha deltas amplos ao executor, sem limitar arquivos.
        for number in range(4):
            self.commit(f"internal/example/extra{number}.go", "package example\n")
        result = self.run_local_job()
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("alterados: 4", result.stdout)
        self.assertIn("test:mutation\n--no-evaluate-rule-changes", result.stdout)

    def test_local_preflight_allows_small_delta(self):
        # Cenário: Encaminha somente um delta Go de produção válido ao executor.
        self.commit("internal/example/logic.go", "package example\n// alterado\n")
        result = self.run_local_job()
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("alterados: 1", result.stdout)
        self.assertIn("test:mutation\n--no-evaluate-rule-changes", result.stdout)

    def test_local_preflight_excludes_test_files(self):
        # Cenário: Testes alterados não ampliam o custo da mutação.
        self.commit("internal/example/logic_test.go", "package example\n")
        result = self.run_local_job()
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("alterados: 0", result.stdout)

    def test_local_worktree_preflight_selects_only_modified_production_file(self):
        # Cenário: Homologa um único arquivo Go rastreado sem criar commit.
        (self.repo / "internal/example/logic.go").write_text(
            "package example\n// alteração local\n", encoding="utf-8"
        )
        result = self.run_local_job(local_worktree=True)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("internal/example/logic.go", result.stdout)
        self.assertIn("DEX_MUTATION_LOCAL_WORKTREE=1", result.stdout)
        self.assertIn("Linhas dos arquivos selecionados: 2", result.stdout)

    def test_local_job_cleans_stale_mutation_json(self):
        # Cenário: Um JSON antigo nunca é apresentado como resultado atual.
        (self.repo / "internal/example/logic.go").write_text(
            "package example\n// alteração local\n", encoding="utf-8"
        )
        report = self.repo / "reports/test/mutation/changed"
        report.mkdir(parents=True)
        (report / "gremlins.json").write_text(
            '{"files":[{"file_name":"cmd/testorder/main.go"}]}',
            encoding="utf-8",
        )
        result = self.run_local_job(local_worktree=True)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertFalse((report / "gremlins.json").exists())

    def test_local_worktree_rejects_test_only_delta(self):
        # Cenário: Não inicia Docker quando somente testes Go foram modificados.
        (self.repo / "internal/example/logic_test.go").write_text(
            "package example\n", encoding="utf-8"
        )
        result = self.run_local_job(local_worktree=True)
        self.assertEqual(result.returncode, 2, result.stdout + result.stderr)
        self.assertIn("Nenhum arquivo Go de produção", result.stderr)
        self.assertNotIn("test:mutation\n--no-evaluate-rule-changes", result.stdout)

    def test_local_worktree_executor_uses_only_tracked_diff(self):
        # Cenário: O runner usa HEAD como base somente no modo local explícito.
        (self.repo / "internal/example/logic.go").write_text(
            "package example\n// alteração local\n", encoding="utf-8"
        )
        result = self.run_ci(DEX_MUTATION_LOCAL_WORKTREE="1")
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("Arquivos de produção alterados: 1", result.stdout)
        self.assertIn("Escopo da cobertura: módulo Go", result.stdout)
        self.assertEqual(
            self.record.read_text(encoding="utf-8").splitlines(),
            ["--changed", "HEAD", "1,0"],
        )

    def test_ci_flag_uses_incremental_executor(self):
        # Cenário: A mesma tarefa aceita --ci sem iniciar mutação completa
        self.commit("README.md", "Alteração documental\n")
        shutil.copyfile(ROOT / "scripts" / "test-mutation.sh", self.repo / "scripts" / "test-mutation.sh")
        result = self.run_ci(entrypoint="scripts/test-mutation.sh")
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("mutação dispensada", result.stdout)
        self.assertFalse(self.record.exists())

    def test_mutation_uses_only_committed_production_delta(self):
        self.commit("internal/example/logic.go", "package example\n// alteração\n")
        result = self.run_ci()
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertEqual(self.record.read_text(encoding="utf-8").splitlines(),
                         ["--changed", self.base, "1,1"])
        self.assertIn("Arquivos de produção alterados: 1", result.stdout)

    def test_test_only_delta_does_not_start_mutation(self):
        self.commit("internal/example/logic_test.go", "package example\n")
        result = self.run_ci()
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertFalse(self.record.exists())
        self.assertIn("mutação dispensada", result.stdout)
        self.assertTrue((self.repo / "reports/test/mutation.html").is_file())

    def test_large_delta_is_analyzed_without_file_limit(self):
        for number in range(201):
            path = self.repo / "internal" / "example" / f"extra{number}.go"
            path.write_text("package example\n", encoding="utf-8")
        self.git("add", "internal/example")
        self.git("commit", "-q", "-m", "delta amplo")
        result = self.run_ci()
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("Arquivos de produção alterados: 201", result.stdout)
        self.assertEqual(self.record.read_text(encoding="utf-8").splitlines(),
                         ["--changed", self.base, "1,1"])

    def test_large_file_is_analyzed_without_line_limit(self):
        self.commit("main.go", "package main\n" + "// alteração\n" * 10001)
        result = self.run_ci()
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("Linhas dos arquivos selecionados: 10002", result.stdout)
        self.assertTrue(self.record.exists())

    def test_incremental_budget_is_bounded(self):
        self.commit("main.go", "package main\n// alteração\n")
        for value in ("29", "3001", "invalid"):
            with self.subTest(value=value):
                result = self.run_ci(DEX_MUTATION_BUDGET_SECONDS=value)
                self.assertEqual(result.returncode, 2, result.stdout + result.stderr)
                self.assertIn("DEX_MUTATION_BUDGET_SECONDS inválido", result.stderr)
                self.assertFalse(self.record.exists())
        result = self.run_ci(DEX_MUTATION_BUDGET_SECONDS="3000")
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("Orçamento: 3000s de mutação", result.stdout)

    def test_new_uncommitted_go_file_is_rejected(self):
        self.commit("README.md", "Alteração documental\n")
        (self.repo / "novo.go").write_text("package main\n", encoding="utf-8")
        result = self.run_ci()
        self.assertEqual(result.returncode, 2)
        self.assertIn("novos não commitados", result.stderr)
        self.assertFalse(self.record.exists())

    def test_git_diff_failure_is_not_a_valid_empty_selection(self):
        self.commit("internal/example/logic.go", "package example\n// alteração\n")
        real_git = shutil.which("git")
        self.assertIsNotNone(real_git)
        git = self.bin / "git"
        git.write_text(
            '#!/bin/sh\n'
            'if [ "$1" = "diff" ] && [ "$2" = "--name-only" ]; then exit 17; fi\n'
            f'exec "{real_git}" "$@"\n',
            encoding="utf-8",
        )
        git.chmod(0o755)
        result = self.run_ci()
        self.assertEqual(result.returncode, 2, result.stdout + result.stderr)
        self.assertIn("Não foi possível calcular o delta Git", result.stderr)
        self.assertFalse(self.record.exists())

    def test_multi_package_delta_uses_module_coverage(self):
        # Cenário: Preserva o delta de produção e coleta cobertura entre pacotes.
        self.commit("main.go", "package main\n// alteração\n")
        self.commit("internal/example/logic.go", "package example\n// alteração\n")
        result = self.run_ci(DEX_MUTATION_PACKAGE_DIR="internal/example")
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("Arquivos de produção alterados: 2", result.stdout)
        self.assertIn("Escopo da cobertura: módulo Go", result.stdout)
        self.assertEqual(self.record.read_text(encoding="utf-8").splitlines(),
                         ["--changed", self.base, "1,1"])
        self.assertEqual((self.root / "package.txt").read_text(encoding="utf-8"), "")

    def test_local_worktree_accepts_multiple_packages(self):
        (self.repo / "main.go").write_text("package main\n// alteração\n", encoding="utf-8")
        (self.repo / "internal/example/logic.go").write_text(
            "package example\n// alteração\n", encoding="utf-8"
        )
        result = self.run_local_job(local_worktree=True)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("2 arquivo(s) Go de produção", result.stdout)
        self.assertIn("--no-evaluate-rule-changes", result.stdout)

    def test_missing_merge_request_base_fails_closed(self):
        self.commit("main.go", "package main\n// alteração\n")
        result = self.run_ci(CI_MERGE_REQUEST_DIFF_BASE_SHA="")
        self.assertEqual(result.returncode, 2)
        self.assertFalse(self.record.exists())
        self.assertIn("Referência-base", result.stderr)

    def test_merged_result_does_not_expand_delta(self):
        self.commit("main.go", "package main\n// alteração\n")
        result = self.run_ci(CI_MERGE_REQUEST_EVENT_TYPE="merged_result")
        self.assertEqual(result.returncode, 2, result.stdout + result.stderr)
        self.assertIn("merged results", result.stderr)
        self.assertFalse(self.record.exists())

    def test_push_on_main_uses_previous_commit(self):
        self.commit("main.go", "package main\n// alteração\n")
        result = self.run_ci(CI_PIPELINE_SOURCE="push", CI_COMMIT_BRANCH="main")
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertEqual(self.record.read_text(encoding="utf-8").splitlines()[:2],
                         ["--changed", self.base])

    def test_push_on_protected_integration_uses_previous_commit(self):
        self.commit("main.go", "package main\n// alteração\n")
        for branch in ("milestone/11-host-local", "release/v0.2.0"):
            with self.subTest(branch=branch):
                result = self.run_ci(CI_PIPELINE_SOURCE="push", CI_COMMIT_BRANCH=branch,
                                     CI_COMMIT_REF_PROTECTED="true")
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
                self.assertEqual(self.record.read_text(encoding="utf-8").splitlines()[:2],
                                 ["--changed", self.base])

    def test_push_on_unprotected_integration_is_rejected(self):
        self.commit("main.go", "package main\n// alteração\n")
        result = self.run_ci(CI_PIPELINE_SOURCE="push", CI_COMMIT_BRANCH="milestone/11-host-local",
                             CI_COMMIT_REF_PROTECTED="false")
        self.assertEqual(result.returncode, 2)
        self.assertFalse(self.record.exists())

    def test_local_preflight_accepts_protected_integration_push(self):
        self.commit("main.go", "package main\n// alteração\n")
        result = self.run_local_job(CI_PIPELINE_SOURCE="push", CI_DEFAULT_BRANCH="main",
                                    CI_COMMIT_BRANCH="milestone/11-host-local",
                                    CI_COMMIT_REF_PROTECTED="true", CI_COMMIT_BEFORE_SHA=self.base)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("alterados: 1", result.stdout)

    def test_push_on_other_branch_is_rejected(self):
        self.commit("main.go", "package main\n// alteração\n")
        result = self.run_ci(CI_PIPELINE_SOURCE="push", CI_COMMIT_BRANCH="feature")
        self.assertEqual(result.returncode, 2)
        self.assertFalse(self.record.exists())

    def test_uncommitted_go_file_is_rejected(self):
        self.commit("README.md", "Alteração documental\n")
        (self.repo / "main.go").write_text("package main\n// não commitado\n", encoding="utf-8")
        result = self.run_ci()
        self.assertEqual(result.returncode, 2)
        self.assertIn("fora do commit", result.stderr)
        self.assertFalse(self.record.exists())

    def test_timeout_preserves_diagnostic_html(self):
        self.commit("main.go", "package main\n// alteração\n")
        timeout = self.bin / "timeout"
        timeout.write_text("#!/bin/sh\nexit 124\n", encoding="utf-8")
        timeout.chmod(0o755)
        result = self.run_ci()
        self.assertEqual(result.returncode, 124, result.stdout + result.stderr)
        report = self.repo / "reports/test/mutation/changed"
        self.assertIn("timed_out", (report / "mutation.html").read_text(encoding="utf-8"))
        self.assertIn('"state": "timed_out"', (report / "metadata.json").read_text(encoding="utf-8"))

    def test_invalid_commit_reference_is_rejected(self):
        self.commit("main.go", "package main\n// alteração\n")
        result = self.run_ci(CI_MERGE_REQUEST_DIFF_BASE_SHA="a" * 40)
        self.assertEqual(result.returncode, 2)
        self.assertFalse(self.record.exists())
        self.assertIn("não está disponível", result.stderr)

    def test_local_ci_rejects_full_and_off_before_docker(self):
        for mode in ("full", "off"):
            with self.subTest(mode=mode):
                result = self.run_local_job(DEX_MUTATION_MODE=mode)
                self.assertEqual(result.returncode, 2)
                self.assertIn("mise run test:mutation", result.stderr)
                self.assertNotIn("--no-evaluate-rule-changes", result.stdout)

    def full(self, **overrides):
        return self.run_ci(**{
            "DEX_MUTATION_MODE": "full", "CI_PIPELINE_SOURCE": "schedule",
            "CI_COMMIT_BRANCH": "main", "CI_COMMIT_REF_PROTECTED": "true",
            "CI_COMMIT_BEFORE_SHA": "", **overrides,
        })

    def test_full_uses_existing_executor_without_delta_or_package(self):
        for event in ("schedule", "push", "web"):
            with self.subTest(event=event):
                result = self.full(CI_PIPELINE_SOURCE=event)
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
                self.assertEqual(self.record.read_text(encoding="utf-8").splitlines(), ["", "1,1"])
                self.assertIn("Mutação completa concluída", result.stdout)

    def test_full_manual_in_protected_integration(self):
        for branch in ("milestone/11-host-local", "release/v0.2.0"):
            with self.subTest(branch=branch):
                result = self.full(CI_PIPELINE_SOURCE="web", CI_COMMIT_BRANCH=branch)
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
                self.assertEqual(self.record.read_text(encoding="utf-8").splitlines(), ["", "1,1"])

    def test_full_ignores_inherited_pipeline_context(self):
        # Cenário: Uma pipeline de tag não contamina o contexto simulado.
        with patch.dict(os.environ, {
            "CI_COMMIT_TAG": "v0.1.0",
            "CI_COMMIT_REF_PROTECTED": "false",
            "DEX_MUTATION_LOCAL_WORKTREE": "1",
            "DEX_MUTATION_FULL_BUDGET_SECONDS": "invalid",
            "GIT_DIR": str(self.root / "outside.git"),
        }):
            result = self.full()

        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertEqual(self.record.read_text(encoding="utf-8").splitlines(), ["", "1,1"])

    def test_full_rejects_automatic_integration_event(self):
        for event in ("push", "schedule"):
            with self.subTest(event=event):
                result = self.full(CI_PIPELINE_SOURCE=event, CI_COMMIT_BRANCH="milestone/11-host-local")
                self.assertEqual(result.returncode, 2)
                self.assertFalse(self.record.exists())

    def test_full_rejects_unprotected_or_wrong_context(self):
        for values in ({"CI_COMMIT_REF_PROTECTED": "false"}, {"CI_COMMIT_BRANCH": "feature"},
                       {"CI_PIPELINE_SOURCE": "merge_request_event"}, {"CI_COMMIT_TAG": "v1.0.0"},
                       {"DEX_MUTATION_LOCAL_WORKTREE": "1"}):
            with self.subTest(values=values):
                result = self.full(**values)
                self.assertEqual(result.returncode, 2, result.stdout + result.stderr)
                self.assertFalse(self.record.exists())

    def test_full_rejects_uncommitted_snapshot(self):
        (self.repo / "main.go").write_text("package main\n// alterado\n", encoding="utf-8")
        result = self.full()
        self.assertEqual(result.returncode, 2)
        self.assertFalse(self.record.exists())

    def test_full_rejects_invalid_budget(self):
        result = self.full(DEX_MUTATION_FULL_BUDGET_SECONDS="3001")
        self.assertEqual(result.returncode, 2)
        self.assertIn("DEX_MUTATION_FULL_BUDGET_SECONDS inválido", result.stderr)
        self.assertFalse(self.record.exists())

    def test_off_and_invalid_mode_never_run_engine(self):
        for mode, code in (("off", 0), ("invalid", 2)):
            with self.subTest(mode=mode):
                result = self.run_ci(DEX_MUTATION_MODE=mode)
                self.assertEqual(result.returncode, code)
                self.assertFalse(self.record.exists())

    def test_full_timeout_clears_previous_profile(self):
        report = self.repo / "reports/test/mutation"
        report.mkdir(parents=True)
        (report / "gremlins.json").write_text("{}", encoding="utf-8")
        timeout = self.bin / "timeout"
        timeout.write_text("#!/bin/sh\nexit 124\n", encoding="utf-8")
        timeout.chmod(0o755)
        result = self.full()
        self.assertEqual(result.returncode, 124, result.stdout + result.stderr)
        self.assertFalse((report / "gremlins.json").exists())
        self.assertIn("timed_out", (report / "mutation.html").read_text(encoding="utf-8"))


if __name__ == "__main__":
    unittest.main()
