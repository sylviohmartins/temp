from __future__ import annotations

import ast
import os
import re
import subprocess
import sys
from pathlib import Path

import yaml


class Loader(yaml.SafeLoader):
    pass


Loader.add_constructor("!reference", lambda loader, node: loader.construct_sequence(node))

DEFAULT_BRANCH = os.environ.get("CI_DEFAULT_BRANCH", "main")
root = yaml.load(Path(".gitlab-ci.yml").read_text(), Loader=Loader)
documents = [
    yaml.load(path.read_text(), Loader=Loader)
    for path in sorted(Path(".gitlab/ci").glob("*.yml"))
]
templates = {key: value for doc in documents for key, value in doc.items() if key.startswith(".")}
jobs = {
    key: value
    for doc in documents
    for key, value in doc.items()
    if isinstance(value, dict) and "stage" in value and not key.startswith(".")
}


def glob_match(pattern: str, filename: str) -> bool:
    output = "^"
    index = 0
    while index < len(pattern):
        if pattern[index : index + 3] == "**/":
            output += "(?:.*/)?"
            index += 3
        elif pattern[index : index + 2] == "**":
            output += ".*"
            index += 2
        elif pattern[index] == "*":
            output += "[^/]*"
            index += 1
        elif pattern[index] == "?":
            output += "[^/]"
            index += 1
        else:
            output += re.escape(pattern[index])
            index += 1
    return re.fullmatch(output[1:], filename) is not None


def check_condition(expression: str, values: dict[str, str]) -> bool:
    def regex_replace(match: re.Match[str]) -> str:
        source = values.get(match[1], "")
        pattern = match[2].replace(r"\/", "/")
        return str(re.search(pattern, source) is not None)

    expression = re.sub(r"\$([A-Z_]+)\s*=~\s*/((?:\\.|[^/])*)/", regex_replace, expression)

    def equality_replace(match: re.Match[str]) -> str:
        expected = values.get(match[3], "") if match[3] else match[4]
        equal = values.get(match[1], "") == expected
        return str(equal if match[2] == "==" else not equal)

    expression = re.sub(
        r'\$([A-Z_]+)\s*(==|!=)\s*(?:\$([A-Z_]+)|"([^"]*)")',
        equality_replace,
        expression,
    )
    expression = re.sub(
        r"\$([A-Z_]+)",
        lambda match: str(bool(values.get(match[1], ""))),
        expression,
    )
    expression = expression.replace("&&", " and ").replace("||", " or ")
    parsed = ast.parse(expression, mode="eval")

    def evaluate(node: ast.AST) -> bool:
        if isinstance(node, ast.Expression):
            return evaluate(node.body)
        if isinstance(node, ast.BoolOp) and isinstance(node.op, ast.And):
            return all(evaluate(value) for value in node.values)
        if isinstance(node, ast.BoolOp) and isinstance(node.op, ast.Or):
            return any(evaluate(value) for value in node.values)
        if isinstance(node, ast.Constant) and type(node.value) is bool:
            return node.value
        raise ValueError(f"Condição desconhecida: {expression}")

    return evaluate(parsed)


def expand_rules(source: list) -> list[dict]:
    result = []
    for item in source:
        if isinstance(item, list):
            template, field = item
            result.extend(expand_rules(templates[template][field]))
        else:
            result.append(item)
    return result


def included(rules: list[dict], values: dict[str, str], paths: tuple[str, ...]) -> bool:
    for rule in expand_rules(rules):
        if "if" in rule and not check_condition(rule["if"], values):
            continue
        if "changes" in rule:
            files = rule["changes"]
            if isinstance(files, dict):
                files = files["paths"]
            changes_apply = values["CI_PIPELINE_SOURCE"] in {"push", "merge_request_event"}
            first_push = (
                values["CI_PIPELINE_SOURCE"] == "push"
                and values["CI_COMMIT_BEFORE_SHA"] == "0" * 40
            )
            compare_to = isinstance(rule["changes"], dict) and bool(rule["changes"].get("compare_to"))
            if changes_apply and not (first_push and not compare_to) and not any(
                glob_match(pattern, path) for pattern in files for path in paths
            ):
                continue
        return rule.get("when", "on_success") != "never"
    return False


def simulate(
    source: str,
    branch: str = "",
    files: tuple[str, ...] = (),
    tag: str = "",
    protected: bool = False,
    open_mr: bool = False,
    first_push: bool = False,
    mr_event_type: str = "detached",
    mutation_mode: str | None = None,
) -> set[str]:
    values = {
        "DEX_MUTATION_MODE": mutation_mode if mutation_mode is not None else root["variables"]["DEX_MUTATION_MODE"],
        "CI_PIPELINE_SOURCE": source,
        "CI_MERGE_REQUEST_EVENT_TYPE": mr_event_type if source == "merge_request_event" else "",
        "CI_COMMIT_BRANCH": branch,
        "CI_DEFAULT_BRANCH": DEFAULT_BRANCH,
        "CI_OPEN_MERGE_REQUESTS": "1" if open_mr else "",
        "CI_COMMIT_BEFORE_SHA": "0" * 40 if first_push else "f" * 40,
        "CI_COMMIT_TAG": tag,
        "CI_COMMIT_REF_PROTECTED": "true" if protected else "false",
    }
    if not included(root["workflow"]["rules"], values, files):
        return set()
    result = {
        name for name, job in jobs.items() if included(job["rules"], values, files)
    }
    for name in result:
        for dependency in jobs[name].get("needs", []):
            needed = dependency if isinstance(dependency, str) else dependency["job"]
            optional = isinstance(dependency, dict) and dependency.get("optional", False)
            if needed not in result and not optional:
                raise AssertionError(f"{name}: needs inexistente {needed}")
        for needed in jobs[name].get("dependencies", []):
            if needed not in result:
                raise AssertionError(f"{name}: artifact de job inexistente {needed}")
    return result


GO = {"quality:code", "build:cli", "test:unit", "test:integration", "security:deps", "security:sast"}
DOCS = {"build:docs"}
SECRETS = {"security:secrets"}
CI = {"quality:ci"}
PAGES = {"deploy:docs"}
TAG = {"release:package", "release:publish"}
SCHEDULE = {"test:race", "security:sbom"}
MUTATION = {"test:mutation"}

cases = [
    ("README geral", dict(source="push", branch=DEFAULT_BRANCH, files=("README.md",)), set()),
    ("README MR", dict(source="merge_request_event", files=("README.md",)), CI | SECRETS),
    ("Ignorados do Git MR", dict(source="merge_request_event", files=(".gitignore",)), CI | SECRETS),
    ("MR sem alterações relevantes", dict(source="merge_request_event", files=("AGENTS.md",)), CI | SECRETS),
    ("MR sem delta informado", dict(source="merge_request_event"), CI | SECRETS),
    ("README interno", dict(source="push", branch=DEFAULT_BRANCH, files=(".gitlab/ci/README.md",)), set()),
    ("Instruções de agentes", dict(source="push", branch=DEFAULT_BRANCH, files=("AGENTS.md",)), set()),
    ("Ignorados do Git", dict(source="push", branch=DEFAULT_BRANCH, files=(".gitignore",)), set()),
    ("Documentação principal", dict(source="push", branch=DEFAULT_BRANCH, files=("docs/index.md",)), DOCS | SECRETS | PAGES),
    ("Página de guia", dict(source="push", branch=DEFAULT_BRANCH, files=("docs/guide/logs-get.md",)), DOCS | SECRETS | PAGES),
    ("Lockfile Bun", dict(source="push", branch=DEFAULT_BRANCH, files=("docs/bun.lock",)), DOCS | SECRETS | PAGES),
    ("Configuração VitePress", dict(source="push", branch=DEFAULT_BRANCH, files=("docs/.vitepress/config.mts",)), DOCS | SECRETS | PAGES),
    ("Documentação MR", dict(source="merge_request_event", files=("docs/reference/index.md",)), CI | DOCS | SECRETS),
    ("Documentação feature", dict(source="push", branch="feature/docs", files=("docs/guide/security.md",)), DOCS),
    ("Schema compartilhado na branch padrão", dict(source="push", branch=DEFAULT_BRANCH, files=("schemas/v5/common.schema.json",)), GO | SECRETS),
    ("Expectativa de fixture na branch padrão", dict(source="push", branch=DEFAULT_BRANCH, files=("testdata/inventory/v5/invalid/semantic/unknown-project/expected.json",)), GO | SECRETS),
    ("Configuração lint MR", dict(source="merge_request_event", files=(".golangci.yml",)), CI | GO | SECRETS),
    ("Configuração lint na main", dict(source="push", branch=DEFAULT_BRANCH, files=(".golangci.yml",)), GO | SECRETS),
    ("Configuração lint primeiro push", dict(source="push", branch="feature/lint", first_push=True, files=(".golangci.yml",)), GO),
    ("Código MR", dict(source="merge_request_event", files=("internal/logs/get/run.go",)), CI | GO | SECRETS | MUTATION),
    ("MR merged result", dict(source="merge_request_event", mr_event_type="merged_result", files=("internal/logs/get/run.go",)), CI | GO | SECRETS),
    ("Somente teste Go na MR", dict(source="merge_request_event", files=("internal/logs/get/run_test.go",)), CI | GO | SECRETS | MUTATION),
    ("Código Go na main", dict(source="push", branch=DEFAULT_BRANCH, files=("internal/logs/get/run.go",)), GO | SECRETS | MUTATION),
    ("Template de cobertura", dict(source="merge_request_event", files=("internal/tools/coverreport/report.html",)), CI | GO | SECRETS),
    ("JavaScript de cobertura", dict(source="merge_request_event", files=("internal/tools/coverreport/explorer.js",)), CI | GO | SECRETS),
    ("Tema compartilhado", dict(source="merge_request_event", files=("internal/tools/reporting/assets/theme.css",)), CI | GO | SECRETS),
    ("Template de execução", dict(source="merge_request_event", files=("internal/tools/testreport/report.html",)), CI | GO | SECRETS),
    ("Template de lint na MR", dict(source="merge_request_event", files=("internal/tools/lintreport/report.html",)), CI | GO | SECRETS),
    ("Template de lint na main", dict(source="push", branch=DEFAULT_BRANCH, files=("internal/tools/lintreport/report.html",)), GO | SECRETS),
    ("Template de lint no primeiro push", dict(source="push", branch="feature/lint", first_push=True, files=("internal/tools/lintreport/report.html",)), GO),
    ("Orquestração de lint na MR", dict(source="merge_request_event", files=("scripts/lint-report.sh",)), CI | GO | SECRETS),
    ("Schema v5 alterado", dict(source="merge_request_event", files=("schemas/v5/logs.schema.json",)), CI | GO | SECRETS),
    ("Fixture de inventário v5", dict(source="push", branch=DEFAULT_BRANCH, files=("testdata/inventory/v5/valid/websphere-shared-host/index.yaml",)), GO | SECRETS),
    ("Fixture inválida v5", dict(source="merge_request_event", files=("testdata/inventory/v5/invalid/semantic/S19/input.yaml",)), CI | GO | SECRETS),
    ("Código main", dict(source="push", branch=DEFAULT_BRANCH, files=("go.mod",)), GO | SECRETS),
    ("Código release", dict(source="push", branch="release/0.2", files=("main.go",)), GO | SECRETS),
    ("Código hotfix", dict(source="push", branch="hotfix/fix", files=("internal/logs/get/run.go",)), GO | SECRETS),
    ("Documentação release", dict(source="push", branch="release/0.2", files=("docs/index.md",)), DOCS | SECRETS),
    ("Push com MR aberto", dict(source="push", branch="feature/docs", open_mr=True, files=("main.go",)), set()),
    ("Main com MR de sincronização aberta", dict(source="push", branch=DEFAULT_BRANCH, open_mr=True, files=("main.go",)), GO | SECRETS | MUTATION),
    ("Milestone com MR de promoção aberta", dict(source="push", branch="milestone/11-host-local", open_mr=True, protected=True, files=("main.go",)), GO | SECRETS | MUTATION),
    ("Release com MR de promoção aberta", dict(source="push", branch="release/v0.2.0", open_mr=True, protected=True, files=("main.go",)), GO | SECRETS | MUTATION),
    ("Milestone sem publicação Pages", dict(source="push", branch="milestone/11-host-local", protected=True, files=("docs/index.md",)), DOCS | SECRETS),
    ("Primeiro push milestone", dict(source="push", branch="milestone/11-host-local", protected=True, first_push=True, files=("main.go",)), GO | SECRETS),
    ("Milestone desprotegida sem mutação automática", dict(source="push", branch="milestone/11-host-local", files=("main.go",)), GO | SECRETS),
    ("Mutação full manual em milestone protegida", dict(source="web", branch="milestone/11-host-local", protected=True, mutation_mode="full"), GO | CI | DOCS | SECRETS | MUTATION),
    ("Mutação full manual em release protegida", dict(source="web", branch="release/v0.2.0", protected=True, mutation_mode="full"), GO | CI | DOCS | SECRETS | MUTATION),
    ("Primeiro push somente README", dict(source="push", branch="feature/readme", first_push=True, files=("README.md",)), set()),
    ("Primeiro push somente documentação", dict(source="push", branch="feature/docs", first_push=True, files=("docs/guide/logs-get.md",)), DOCS),
    ("Primeiro push somente código", dict(source="push", branch="feature/go", first_push=True, files=("internal/logs/get/run.go",)), GO),
    ("Primeiro push somente CI", dict(source="push", branch="feature/ci", first_push=True, files=(".gitlab/ci/release.yml",)), CI),
    ("Primeiro push com MR aberto", dict(source="push", branch="feature/go", open_mr=True, first_push=True, files=("main.go",)), set()),
    ("Push posterior apenas README", dict(source="push", branch="feature/go", files=("README.md",)), set()),
    ("CI interno", dict(source="push", branch=DEFAULT_BRANCH, files=(".gitlab/ci/scripts/check-ci.py",)), CI | SECRETS),
    ("Validador SAST na main", dict(source="push", branch=DEFAULT_BRANCH, files=(".gitlab/ci/scripts/check-sast.py",)), CI | SECRETS | {"security:sast"}),
    ("Validador SAST na MR", dict(source="merge_request_event", files=(".gitlab/ci/scripts/check-sast.py",)), CI | SECRETS | {"security:sast"}),
    ("Validador SAST primeiro push", dict(source="push", branch="feature/sast", first_push=True, files=(".gitlab/ci/scripts/check-sast.py",)), CI | {"security:sast"}),
    ("Release YAML", dict(source="push", branch=DEFAULT_BRANCH, files=(".gitlab/ci/release.yml",)), CI | SECRETS),
    ("GoReleaser", dict(source="push", branch=DEFAULT_BRANCH, files=(".goreleaser.yaml",)), CI | GO | SECRETS),
    ("Configuração do Pages", dict(source="push", branch=DEFAULT_BRANCH, files=(".gitlab/ci/pages.yml",)), CI | DOCS | PAGES | SECRETS),
    ("Configuração Go", dict(source="push", branch=DEFAULT_BRANCH, files=(".gitlab/ci/test.yml",)), CI | GO | SECRETS),
    ("CI principal", dict(source="push", branch=DEFAULT_BRANCH, files=(".gitlab-ci.yml",)), CI | GO | DOCS | PAGES | SECRETS),
    ("Instalador mise na main", dict(source="push", branch=DEFAULT_BRANCH, files=(".gitlab/ci/scripts/setup-mise.sh",)), CI | GO | DOCS | PAGES | SECRETS),
    ("Instalador mise na MR", dict(source="merge_request_event", files=(".gitlab/ci/scripts/setup-mise.sh",)), CI | GO | DOCS | SECRETS),
    ("Instalador mise primeiro push", dict(source="push", branch="feature/ci", first_push=True, files=(".gitlab/ci/scripts/setup-mise.sh",)), CI | GO | DOCS),
    ("Configuração compartilhada na main", dict(source="push", branch=DEFAULT_BRANCH, files=(".gitlab/ci/common.yml",)), CI | GO | DOCS | PAGES | SECRETS),
    ("Configuração compartilhada na MR", dict(source="merge_request_event", files=(".gitlab/ci/common.yml",)), CI | GO | DOCS | SECRETS),
    ("Configuração compartilhada primeiro push", dict(source="push", branch="feature/ci", first_push=True, files=(".gitlab/ci/common.yml",)), CI | GO | DOCS),
    ("Código e site", dict(source="push", branch=DEFAULT_BRANCH, files=("main.go", "docs/index.md")), GO | DOCS | PAGES | SECRETS | MUTATION),
    ("Tarefas mise", dict(source="push", branch=DEFAULT_BRANCH, files=(".mise.toml",)), GO | DOCS | CI | PAGES | SECRETS),
    ("Script da documentação", dict(source="push", branch=DEFAULT_BRANCH, files=("scripts/docs-build.sh",)), GO | DOCS | CI | PAGES | SECRETS),
    ("Executor CI local", dict(source="push", branch=DEFAULT_BRANCH, files=("scripts/ci-local.sh",)), GO | CI | SECRETS),
    ("Agendamento", dict(source="schedule", branch=DEFAULT_BRANCH), (GO - {"build:cli"}) | CI | SECRETS | SCHEDULE),
    ("Mutação off na main", dict(source="push", branch=DEFAULT_BRANCH, files=("main.go",), mutation_mode="off"), GO | SECRETS),
    ("Mutação off em MR", dict(source="merge_request_event", files=("main.go",), mutation_mode="off"), CI | GO | SECRETS),
    ("Mutação full na main protegida", dict(source="push", branch=DEFAULT_BRANCH, protected=True, files=("main.go",), mutation_mode="full"), GO | SECRETS | MUTATION),
    ("Mutação full na main desprotegida", dict(source="push", branch=DEFAULT_BRANCH, files=("main.go",), mutation_mode="full"), GO | SECRETS),
    ("Mutação full em MR", dict(source="merge_request_event", files=("main.go",), mutation_mode="full"), CI | GO | SECRETS),
    ("Mutação full em feature", dict(source="push", branch="feature/mutation", protected=True, files=("main.go",), mutation_mode="full"), GO),
    ("Mutação full somente docs", dict(source="push", branch=DEFAULT_BRANCH, protected=True, files=("docs/index.md",), mutation_mode="full"), DOCS | SECRETS | PAGES),
    ("Mutação full agendada", dict(source="schedule", branch=DEFAULT_BRANCH, protected=True, mutation_mode="full"), (GO - {"build:cli"}) | CI | SECRETS | SCHEDULE | MUTATION),
    ("Mutação full agendada desprotegida", dict(source="schedule", branch=DEFAULT_BRANCH, mutation_mode="full"), (GO - {"build:cli"}) | CI | SECRETS | SCHEDULE),
    ("Mutação full manual", dict(source="web", branch=DEFAULT_BRANCH, protected=True, mutation_mode="full"), GO | CI | DOCS | SECRETS | MUTATION),
    ("Mutação full manual desprotegida", dict(source="web", branch=DEFAULT_BRANCH, mutation_mode="full"), GO | CI | DOCS | SECRETS),
    ("Mutação full em tag", dict(source="push", tag="v0.2.0", protected=True, mutation_mode="full"), (GO - {"build:cli"}) | CI | SECRETS | TAG),
    ("Agendamento não padrão", dict(source="schedule", branch="release/0.2"), set()),
    ("Manual", dict(source="web", branch=DEFAULT_BRANCH), GO | CI | DOCS | SECRETS),
    ("Tag protegida", dict(source="push", tag="v0.2.0", protected=True), (GO - {"build:cli"}) | CI | SECRETS | TAG),
    ("Tag não protegida", dict(source="push", tag="v0.2.0"), set()),
    ("Tag inválida", dict(source="push", tag="test-build", protected=True), set()),
]

for label, context, expected in cases:
    actual = simulate(**context)
    if actual != expected:
        raise AssertionError(
            f"{label}: jobs incorretos\nEsperado: {sorted(expected)}\nObtido: {sorted(actual)}"
        )

print(f"Fluxos de CI válidos: {len(cases)} cenários.")


# Exercita o gate real de nomenclatura, independentemente da seleção dos jobs.
milestone_branch = "milestone/11-host-local"
release_branch = "release/v0.2.0"
branch_cases = [
    *[(f"{kind}/37-contratos", milestone_branch, True)
      for kind in ("feature", "bugfix", "refactor", "test", "docs", "chore")],
    *[(f"{kind}/37-contratos", DEFAULT_BRANCH, False)
      for kind in ("feature", "bugfix", "refactor", "test", "docs", "chore")],
    *[(f"{kind}/37-ajuste", release_branch, True)
      for kind in ("bugfix", "test", "docs", "chore")],
    ("chore/88-preparacao-v0-1-1", "release/v0.1.1", True),
    ("chore/88-preparacao-v0.1.1", "release/v0.1.1", False),
    ("feature/37-contratos", release_branch, False),
    ("refactor/37-contratos", release_branch, False),
    ("hotfix/37-corrige-falha", DEFAULT_BRANCH, True),
    ("hotfix/37-corrige-falha", milestone_branch, False),
    (DEFAULT_BRANCH, milestone_branch, True),
    (DEFAULT_BRANCH, release_branch, True),
    (milestone_branch, DEFAULT_BRANCH, True),
    (milestone_branch, release_branch, True),
    (release_branch, DEFAULT_BRANCH, True),
    (milestone_branch, "milestone/12-host-remoto", False),
    (release_branch, milestone_branch, False),
    (release_branch, "release/v0.3.0", False),
    (DEFAULT_BRANCH, DEFAULT_BRANCH, False),
    (milestone_branch, milestone_branch, False),
    ("feature/logs-tail", milestone_branch, False),
    ("feature/0-contratos", milestone_branch, False),
    ("Feature/37-contratos", milestone_branch, False),
    ("feature/37-Contratos", milestone_branch, False),
    ("feature/37-contratos", "milestone/host-local", False),
    ("feature/37-contratos", "milestone/0-host-local", False),
    ("feature/37-contratos", "milestone/11-host_local", False),
    ("release/host", DEFAULT_BRANCH, False),
    ("release/v0.02.0", DEFAULT_BRANCH, False),
    ("minha-branch", DEFAULT_BRANCH, False),
    ("feature/37-contratos", "", False),
    ("", DEFAULT_BRANCH, False),
]
protection_cases = [
    ("feature/37-contratos", milestone_branch, False, {"CI_MERGE_REQUEST_TARGET_BRANCH_PROTECTED": "false"}),
    ("feature/37-contratos", milestone_branch, False, {"CI_MERGE_REQUEST_TARGET_BRANCH_PROTECTED": ""}),
    (milestone_branch, DEFAULT_BRANCH, False, {"CI_MERGE_REQUEST_SOURCE_BRANCH_PROTECTED": "false"}),
    (DEFAULT_BRANCH, milestone_branch, False, {"CI_MERGE_REQUEST_SQUASH_ON_MERGE": "true"}),
    (milestone_branch, release_branch, False, {"CI_MERGE_REQUEST_SQUASH_ON_MERGE": "true"}),
    (release_branch, DEFAULT_BRANCH, False, {"CI_MERGE_REQUEST_SQUASH_ON_MERGE": "true"}),
    ("feature/37-contratos", milestone_branch, True, {"CI_MERGE_REQUEST_SQUASH_ON_MERGE": "true"}),
]
for source, target, expected, overrides in (
    [(source, target, expected, {}) for source, target, expected in branch_cases] + protection_cases
):
    context = {
        **os.environ,
        "CI_PIPELINE_SOURCE": "merge_request_event",
        "CI_MERGE_REQUEST_SOURCE_BRANCH_NAME": source,
        "CI_MERGE_REQUEST_TARGET_BRANCH_NAME": target,
        "CI_DEFAULT_BRANCH": DEFAULT_BRANCH,
        "CI_MERGE_REQUEST_TARGET_BRANCH_PROTECTED": "true",
        "CI_MERGE_REQUEST_SOURCE_BRANCH_PROTECTED": str(
            source == DEFAULT_BRANCH or source.startswith(("milestone/", "release/"))
        ).lower(),
        "CI_MERGE_REQUEST_SQUASH_ON_MERGE": "false",
        **overrides,
    }
    result = subprocess.run(
        [sys.executable, ".gitlab/ci/scripts/check-ci.py"],
        env=context, capture_output=True, text=True, check=False, timeout=15,
    )
    if (result.returncode == 0) != expected or (
        not expected and not any(message in result.stderr for message in (
            "Origem/destino de MR incompatíveis", "Destino de MR sem proteção",
            "Origem de sincronização/promoção sem proteção", "Sincronização/promoção deve preservar ancestralidade",
        ))
    ):
        raise AssertionError(f"Governança inesperada: {source!r} → {target!r}\n{result.stdout}\n{result.stderr}")

print(f"Governança de branches válida: {len(branch_cases) + len(protection_cases)} cenários.")
