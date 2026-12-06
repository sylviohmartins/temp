"""Atualiza indicadores do projeto somente após uma execução elegível da CI."""
import hashlib
import json
import math
import os
import re
import sys
import xml.etree.ElementTree as ET
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.parse import urlencode, urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener


NAMES = {"tests": "Tests", "mutation": "Mutation"}
JOBS = {"tests": "test:integration", "mutation": "test:mutation"}


def eligible(kind, env):
    return (
        env.get("DEX_BADGES_MODE") in ("verify", "update")
        and env.get("GITLAB_CI") == "true"
        and not env.get("GITLAB_CI_LOCAL")
        and env.get("DEX_MUTATION_LOCAL_WORKTREE") != "1"
        and bool(re.fullmatch(r"[1-9][0-9]*", env.get("CI_RUNNER_ID", "")))
        and bool(env.get("CI_JOB_TOKEN"))
        and env.get("CI_JOB_NAME") == JOBS[kind]
        and env.get("CI_JOB_STATUS") == "success"
        and env.get("CI_COMMIT_REF_PROTECTED") == "true"
        and not env.get("CI_COMMIT_TAG")
        and bool(env.get("CI_DEFAULT_BRANCH"))
        and env.get("CI_COMMIT_BRANCH") == env.get("CI_DEFAULT_BRANCH")
        and (kind != "mutation" or env.get("DEX_MUTATION_MODE") == "full")
        and (env.get("CI_PIPELINE_SOURCE") in ("push", "schedule")
             or (kind == "mutation" and env.get("CI_PIPELINE_SOURCE") == "web"))
    )


def test_count(path):
    root = ET.parse(path).getroot()
    if root.tag not in ("testsuite", "testsuites"):
        raise ValueError("Raiz JUnit inválida.")
    cases = root.findall(".//testcase")
    if not cases or root.findall(".//failure") or root.findall(".//error"):
        raise ValueError("JUnit vazio ou com falhas.")
    for suite in root.iter():
        if suite.tag not in ("testsuite", "testsuites"):
            continue
        if any(int(suite.get(key, "0")) != 0 for key in ("failures", "errors")):
            raise ValueError("JUnit com falhas declaradas.")
        if "tests" in suite.attrib and int(suite.attrib["tests"]) != len(suite.findall(".//testcase")):
            raise ValueError("Total JUnit inconsistente.")
    return len(cases)


def metric(kind, root):
    reports = root / "reports/test"
    if kind == "tests":
        total = sum(test_count(reports / suite / "junit.xml") for suite in ("unit", "integration"))
        return "tests", str(total), "007d9c"
    directory = reports / "mutation"
    meta = json.loads((directory / "metadata.json").read_text(encoding="utf-8"))
    if (
        meta.get("schema_version") != 1
        or meta.get("scope", {}).get("mode") != "full"
        or meta.get("execution", {}).get("state") != "completed"
        or meta.get("execution", {}).get("exit_code") != 0
    ):
        raise ValueError("Mutação sem resultado completo concluído.")
    raw = (directory / "gremlins.json").read_bytes()
    if hashlib.sha256(raw).hexdigest() != meta.get("profile_digest"):
        raise ValueError("JSON de mutação incompatível com os metadados.")
    report = json.loads(raw)
    total = report.get("mutants_total")
    score = report.get("test_efficacy")
    if type(total) is not int or total <= 0 or type(score) not in (int, float) or not math.isfinite(score) or not 0 <= score <= 100:
        raise ValueError("Indicador de mutação inválido.")
    color = "44cc11" if score >= 90 else "97ca00" if score >= 80 else "dfb317" if score >= 60 else "e05d44"
    return "mutation", f"{score:g}%", color


class NoRedirect(HTTPRedirectHandler):
    """Não encaminha o job token para destinos redirecionados."""
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def request_json(url, token, payload=None):
    data = None if payload is None else json.dumps(payload).encode("utf-8")
    request = Request(url, data=data, method="GET" if data is None else "PUT",
                      headers={"JOB-TOKEN": token, "Content-Type": "application/json"})
    with build_opener(NoRedirect()).open(request, timeout=10) as response:
        return json.loads(response.read(1024 * 1024 + 1))


def context(env):
    project_id = env.get("CI_PROJECT_ID", "")
    pipeline_id = env.get("CI_PIPELINE_ID", "")
    if not all(re.fullmatch(r"[1-9][0-9]*", value) for value in (project_id, pipeline_id)):
        raise ValueError("Identificadores CI inválidos.")
    server = env["CI_SERVER_URL"].rstrip("/")
    project = env["CI_PROJECT_URL"].rstrip("/")
    api = env["CI_API_V4_URL"].rstrip("/")
    origin = urlsplit(server)
    if (
        origin.scheme != "https" or not origin.hostname or origin.username or origin.password
        or origin.query or origin.fragment or api != server + "/api/v4"
        or not project.startswith(server + "/")
        or urlsplit(project).netloc != origin.netloc
        or urlsplit(project).query or urlsplit(project).fragment
        or env.get("CI_PIPELINE_URL") != f"{project}/-/pipelines/{pipeline_id}"
    ):
        raise ValueError("URLs CI incompatíveis.")
    return f"{api}/projects/{project_id}/badges", project, int(pipeline_id)


def update(kind, root, env, request=request_json):
    if not eligible(kind, env):
        return "Ignorado: contexto não elegível."
    label, value, color = metric(kind, root)
    endpoint, project, pipeline = context(env)
    name = NAMES[kind]
    token = env["CI_JOB_TOKEN"]
    badges = request(endpoint + "?" + urlencode({"name": name}), token)
    if not isinstance(badges, list):
        raise ValueError("Resposta da API inválida.")
    matches = [b for b in badges if isinstance(b, dict) and b.get("name") == name and b.get("kind") == "project"]
    if len(matches) != 1 or type(matches[0].get("id")) is not int or matches[0]["id"] <= 0:
        raise ValueError("Badge de projeto ausente ou duplicado.")
    badge = matches[0]
    link = badge.get("rendered_link_url") or badge.get("link_url", "")
    previous = re.fullmatch(re.escape(project) + r"/-/pipelines/([1-9][0-9]*)", link)
    if previous and int(previous.group(1)) > pipeline:
        return "Ignorado: resultado mais recente já publicado."
    if not previous and link != project + "/-/pipelines":
        raise ValueError("Link anterior fora do contrato de indicadores.")
    image = project + "/-/badges/custom.svg?" + urlencode({
        "key_text": label, "value_text": value, "key_color": "555555",
        "value_color": color, "style": "flat",
    })
    payload = {"link_url": env["CI_PIPELINE_URL"], "image_url": image}
    if env["DEX_BADGES_MODE"] == "verify":
        return f"Verificado: {name} = {value}; nenhuma atualização realizada."
    if all(badge.get(key) == val for key, val in payload.items()):
        return f"Sem alteração: {name} = {value}."
    request(f"{endpoint}/{badge['id']}", token, payload)
    return f"Atualizado: {name} = {value}."


def main():
    if len(sys.argv) != 2 or sys.argv[1] not in NAMES:
        print("Uso: update-badge.py tests|mutation", file=sys.stderr)
        return 2
    try:
        print("Badges · " + update(sys.argv[1], Path.cwd(), os.environ))
    except HTTPError as exc:
        exc.close()
        print(f"Badges · aviso: API respondeu HTTP {exc.code}; indicador não confirmado.", file=sys.stderr)
    except (OSError, ValueError, TypeError, KeyError, AttributeError, ET.ParseError, URLError):
        # Não imprime o corpo HTTP, URLs de autenticação nem valores de credenciais.
        print("Badges · aviso: relatório ou API indisponível; indicador não confirmado.", file=sys.stderr)
    return 0


if __name__ == "__main__":
    sys.exit(main())
