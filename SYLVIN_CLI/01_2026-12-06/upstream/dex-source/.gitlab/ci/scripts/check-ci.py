import os
import re
from pathlib import Path

import yaml

# A validação ocorre no MR para produzir um diagnóstico, sem ocultar o pipeline.
if os.environ.get("CI_PIPELINE_SOURCE") == "merge_request_event":
    source = os.environ.get("CI_MERGE_REQUEST_SOURCE_BRANCH_NAME", "")
    target = os.environ.get("CI_MERGE_REQUEST_TARGET_BRANCH_NAME", "")
    default = os.environ.get("CI_DEFAULT_BRANCH", "")
    work = r"(feature|bugfix|refactor|test|docs|chore)/[1-9][0-9]*-[a-z0-9]+(?:-[a-z0-9]+)*"
    hotfix = r"hotfix/[1-9][0-9]*-[a-z0-9]+(?:-[a-z0-9]+)*"
    milestone = r"milestone/[1-9][0-9]*-[a-z0-9]+(?:-[a-z0-9]+)*"
    release = r"release/v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)"

    def matches(pattern, branch):
        return re.fullmatch(pattern, branch) is not None

    valid = bool(default and source != target and (
        (matches(work, source) and matches(milestone, target))
        or (matches(work, source) and source.split("/")[0] in
            ("bugfix", "test", "docs", "chore") and matches(release, target))
        or (source == default and (matches(milestone, target) or matches(release, target)))
        or (matches(milestone, source) and (target == default or matches(release, target)))
        or ((matches(hotfix, source) or matches(release, source)) and target == default)
    ))
    if not valid:
        raise SystemExit(f"Origem/destino de MR incompatíveis com a governança: {source!r} → {target!r}.")
    if os.environ.get("CI_MERGE_REQUEST_TARGET_BRANCH_PROTECTED") != "true":
        raise SystemExit("Destino de MR sem proteção confirmada.")
    if source == default or matches(milestone, source) or matches(release, source):
        if os.environ.get("CI_MERGE_REQUEST_SOURCE_BRANCH_PROTECTED") != "true":
            raise SystemExit("Origem de sincronização/promoção sem proteção confirmada.")
        if os.environ.get("CI_MERGE_REQUEST_SQUASH_ON_MERGE") == "true":
            raise SystemExit("Sincronização/promoção deve preservar ancestralidade; desative squash.")
    print("Governança do merge request válida.")

ROOT = Path(".")
PIPELINE = ROOT / ".gitlab-ci.yml"
CI_DIR = ROOT / ".gitlab" / "ci"


class GitLabLoader(yaml.SafeLoader):
    pass


def reference(loader, node):
    return loader.construct_sequence(node)


GitLabLoader.add_constructor("!reference", reference)

documents = {}
for path in [PIPELINE, *sorted(CI_DIR.glob("*.yml"))]:
    source = path.read_text(encoding="utf-8")
    if path != PIPELINE:
        marker = "# " + "=" * 76
        if not source.startswith(marker + "\n") or source.count(marker) % 2:
            raise SystemExit(f"Banners de seção inconsistentes em {path}")
    content = yaml.load(source, Loader=GitLabLoader)
    if not isinstance(content, dict):
        raise SystemExit(f"YAML inválido: {path}")
    documents[path.as_posix()] = content

    # O GitLab restringe expose_as a caracteres ASCII, inclusive em templates.
    for name, entry in content.items():
        if not isinstance(entry, dict):
            continue
        artifacts = entry.get("artifacts")
        if not isinstance(artifacts, dict) or "expose_as" not in artifacts:
            continue
        label = artifacts["expose_as"]
        if not isinstance(label, str) or not re.fullmatch(r"[A-Za-z0-9_][A-Za-z0-9_ -]*", label):
            raise SystemExit(
                f"{path}: {name}: artifacts.expose_as exige letras ASCII, "
                "dígitos, hífen, sublinhado e espaços; deve começar por letra, dígito ou sublinhado."
            )

root = documents[PIPELINE.as_posix()]
includes = root.get("include", [])
local_paths = [item["local"] for item in includes if isinstance(item, dict) and "local" in item]
expected = {str(path) for path in CI_DIR.glob("*.yml")}
if set(local_paths) != expected:
    raise SystemExit("Includes locais não correspondem aos arquivos de CI existentes.")

stages = set(root.get("stages", []))
jobs = {
    name: data
    for doc in documents.values()
    for name, data in doc.items()
    if isinstance(data, dict) and not name.startswith(".")
    and name not in {"workflow", "variables", "default"}
    and "stage" in data
}
for name, job in jobs.items():
    if job["stage"] not in stages:
        raise SystemExit(f"Estágio inexistente para {name}: {job['stage']}")

if not jobs:
    raise SystemExit("Nenhum job encontrado.")

JOB_PROPERTY_ORDER = (
    "extends",
    "stage",
    "image",
    "tags",
    "timeout",
    "interruptible",
    "allow_failure",
    "resource_group",
    "needs",
    "dependencies",
    "variables",
    "cache",
    "before_script",
    "script",
    "after_script",
    "coverage",
    "artifacts",
    "pages",
    "environment",
    "rules",
)
JOB_PROPERTY_INDEX = {key: index for index, key in enumerate(JOB_PROPERTY_ORDER)}

for path, document in documents.items():
    if path == PIPELINE.as_posix():
        continue
    for name, entry in document.items():
        if not isinstance(entry, dict) or not (
            name.startswith(".") or "stage" in entry or name in {"semgrep-sast", "secret_detection"}
        ):
            continue
        keys = list(entry)
        unknown = [key for key in keys if key not in JOB_PROPERTY_INDEX]
        if unknown:
            raise SystemExit(f"Propriedades sem ordem definida em {name}: {', '.join(unknown)}")
        if keys != sorted(keys, key=JOB_PROPERTY_INDEX.__getitem__):
            raise SystemExit(f"Ordem das propriedades inconsistente em {name}: {', '.join(keys)}")

for name in ("security:sast", "security:secrets"):
    if jobs.get(name, {}).get("allow_failure") is not False:
        raise SystemExit(f"Job de segurança precisa bloquear falhas: {name}")

# O lint permanece obrigatório; apenas diagnósticos da execução atual são publicados.
quality = jobs.get("quality:code", {})
quality_artifacts = quality.get("artifacts", {})
quality_paths = {
    f"reports/quality/lint/{name}" for name in (
        "lint.txt", "lint.stderr.txt", "lint.json", "lint.html",
        "gl-code-quality-report.json", "status.txt",
    )
}
if quality.get("allow_failure") is not False:
    raise SystemExit("A qualidade Go precisa bloquear falhas.")
if quality_artifacts.get("when") != "always" or quality_artifacts.get("access") != "developer":
    raise SystemExit("Relatórios de qualidade devem ser preservados em falhas com acesso de developer.")
if quality_artifacts.get("expire_in") != jobs.get("test:unit", {}).get("artifacts", {}).get("expire_in"):
    raise SystemExit("Relatórios de qualidade e testes devem usar a mesma retenção.")
if set(quality_artifacts.get("paths", [])) != quality_paths:
    raise SystemExit("Artefatos de qualidade devem conter somente os arquivos da análise atual.")
if quality_artifacts.get("reports") != {
    "codequality": "reports/quality/lint/gl-code-quality-report.json"
}:
    raise SystemExit("Code Quality precisa apontar para o inventário convertido do lint.")

# Mutação configurável, sempre não bloqueante.
mutation = jobs.get("test:mutation", {})
if root.get("variables", {}).get("DEX_MUTATION_MODE") != "changed":
    raise SystemExit("O modo padrão de mutação deve ser changed.")
if os.environ.get("DEX_MUTATION_MODE", "changed") not in ("off", "changed", "full"):
    raise SystemExit("DEX_MUTATION_MODE inválido: use off, changed ou full.")
if mutation.get("timeout") != "1h" or mutation.get("allow_failure") is not True:
    raise SystemExit("Mutação deve ter timeout de uma hora e não bloquear a pipeline.")
if mutation.get("script") != ["mise run test:mutation --ci"]:
    raise SystemExit("Mutação precisa reutilizar a tarefa mise.")
if mutation.get("needs") != [{"job": "test:unit", "artifacts": False}]:
    raise SystemExit("Mutação precisa aguardar testes unitários sem baixar seus artefatos.")
if mutation.get("rules") != [[".mutation-context", "rules"], {"when": "never"}]:
    raise SystemExit("Mutação precisa herdar o template de seleção por modo.")
common = documents[(CI_DIR / "common.yml").as_posix()]
mutation_rules = common.get(".mutation-context", {}).get("rules", [])
expected_rules = [
    ('$DEX_MUTATION_MODE == "changed" && $CI_PIPELINE_SOURCE == "merge_request_event" && $CI_MERGE_REQUEST_EVENT_TYPE == "detached"', True, "manual"),
    ('$DEX_MUTATION_MODE == "changed" && $CI_PIPELINE_SOURCE == "push" && $CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH', True, "on_success"),
    ('$DEX_MUTATION_MODE == "changed" && $CI_PIPELINE_SOURCE == "push" && $CI_COMMIT_BRANCH =~ /^(milestone|release)\\// && $CI_COMMIT_REF_PROTECTED == "true" && $CI_COMMIT_BEFORE_SHA != "0000000000000000000000000000000000000000"', True, "on_success"),
    ('$DEX_MUTATION_MODE == "full" && $CI_PIPELINE_SOURCE == "push" && $CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH && $CI_COMMIT_REF_PROTECTED == "true"', True, "on_success"),
    ('$DEX_MUTATION_MODE == "full" && $CI_PIPELINE_SOURCE == "schedule" && $CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH && $CI_COMMIT_REF_PROTECTED == "true"', False, "on_success"),
    ('$DEX_MUTATION_MODE == "full" && $CI_PIPELINE_SOURCE == "web" && ($CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH || $CI_COMMIT_BRANCH =~ /^(milestone|release)\\//) && $CI_COMMIT_REF_PROTECTED == "true"', False, "manual"),
]
if len(mutation_rules) != len(expected_rules):
    raise SystemExit("Regras de mutação incompletas.")
for rule, (condition, changed, when) in zip(mutation_rules, expected_rules):
    expected = {"if": condition}
    if changed:
        expected["changes"] = ["**/*.go"]
    if when == "manual":
        expected["when"] = when
    if rule != expected:
        raise SystemExit("Regra de mutação incompatível com o contexto autorizado.")
for key, maximum in (("DEX_MUTATION_BUDGET_SECONDS", 3000), ("DEX_MUTATION_FULL_BUDGET_SECONDS", 3000)):
    if not 30 <= int(mutation.get("variables", {}).get(key, "99999")) <= maximum:
        raise SystemExit(f"Orçamento de mutação inválido: {key}.")
if mutation.get("artifacts", {}).get("paths") != ["reports/test/mutation/", "reports/test/mutation.html"]:
    raise SystemExit("A CI precisa publicar os relatórios dos dois escopos.")
if mutation.get("artifacts", {}).get("when") != "always":
    raise SystemExit("Relatórios de mutação devem ser preservados também em falhas.")
if mutation.get("artifacts", {}).get("expire_in") != jobs.get("test:unit", {}).get("artifacts", {}).get("expire_in") or mutation.get("artifacts", {}).get("expire_in") != jobs.get("test:integration", {}).get("artifacts", {}).get("expire_in"):
    raise SystemExit("Os três jobs de testes devem utilizar a mesma retenção de artefatos.")

print(f"Configuração YAML válida: {len(documents)} arquivos e {len(jobs)} jobs.")
