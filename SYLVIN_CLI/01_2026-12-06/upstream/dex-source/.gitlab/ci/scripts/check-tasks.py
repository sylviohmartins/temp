"""Verifica que os jobs compartilham as tarefas versionadas do mise."""

from pathlib import Path
import tomllib

import yaml

ROOT = Path(".")
with (ROOT / ".mise.toml").open("rb") as stream:
    tasks = tomllib.load(stream)["tasks"]

expected = {
    "quality:ci": "quality:ci",
    "quality:code": "quality:code",
    "build:cli": "build",
    "build:docs": "docs:build",
    "test:unit": "test:unit",
    "test:integration": "test:integration",
    "test:race": "test:race",
    "test:mutation": "test:mutation",
    "security:deps": "security:deps",
    "release:package": "release:package",
}

class Loader(yaml.SafeLoader):
    pass

Loader.add_constructor("!reference", lambda loader, node: loader.construct_sequence(node))
jobs = {}
for path in sorted((ROOT / ".gitlab/ci").glob("*.yml")):
    document = yaml.load(path.read_text(encoding="utf-8"), Loader=Loader)
    jobs.update(
        (name, job)
        for name, job in document.items()
        if isinstance(job, dict) and "stage" in job
    )

for job_name, task_name in expected.items():
    if task_name not in tasks:
        raise SystemExit(f"Tarefa mise ausente: {task_name}")
    commands = jobs.get(job_name, {}).get("script", [])
    args = " --ci" if job_name == "test:mutation" else ""
    if commands != [f"mise run {task_name}{args}"]:
        raise SystemExit(f"{job_name}: execução divergente da tarefa mise '{task_name}'")

if tasks["test:mutation"].get("raw_args") is not True:
    raise SystemExit("A tarefa de mutação precisa repassar --ci sem interpretação do mise.")

for name, task in tasks.items():
    if not isinstance(task, dict) or not task.get("description") or not task.get("run"):
        raise SystemExit(f"Tarefa sem descrição ou execução: {name}")

if "release:publish" in tasks:
    raise SystemExit("A publicação real não deve ser uma tarefa mise local.")

print(f"Tarefas mise válidas: {len(tasks)} tarefas e {len(expected)} jobs integrados.")
