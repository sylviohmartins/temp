"""Valida o resultado da análise SAST e bloqueia achados de alta criticidade."""

import json
import sys
from pathlib import Path

SEVERITIES = ("CRITICAL", "HIGH", "MEDIUM", "LOW", "INFO", "UNKNOWN")


def fail(message):
    sys.exit(f"Relatório SAST inválido: {message}")


if len(sys.argv) != 2:
    sys.exit("Uso: check-sast.py RELATÓRIO")

report = Path(sys.argv[1])
if not report.is_file():
    sys.exit("Relatório SAST ausente.")

try:
    data = json.loads(report.read_text(encoding="utf-8"))
except (OSError, ValueError) as error:
    fail(str(error))

if not isinstance(data, dict):
    fail("objeto JSON esperado.")

scan = data.get("scan")
if not isinstance(scan, dict) or scan.get("type") != "sast":
    fail("metadados da análise SAST ausentes ou inválidos.")
if scan.get("status") != "success":
    fail("análise sem conclusão bem-sucedida.")

findings = data.get("vulnerabilities")
if not isinstance(findings, list):
    fail("lista de achados ausente.")

counts = dict.fromkeys(SEVERITIES, 0)
details = []
for finding in findings:
    if not isinstance(finding, dict):
        fail("achado malformado.")
    severity = finding.get("severity")
    if not isinstance(severity, str) or severity.upper() not in SEVERITIES:
        fail("severidade ausente ou inválida.")
    severity = severity.upper()
    location = finding.get("location")
    identifiers = finding.get("identifiers")
    if not isinstance(location, dict) or not isinstance(location.get("file"), str) or not location["file"]:
        fail("localização do achado ausente ou inválida.")
    if not isinstance(identifiers, list) or not identifiers or any(
        not isinstance(value, dict) or not isinstance(value.get("value"), str)
        or not value["value"] for value in identifiers
    ):
        fail("identificadores do achado ausentes ou inválidos.")
    rule = next((value["value"] for value in identifiers if value.get("type") == "semgrep_id"),
                identifiers[0]["value"])
    counts[severity] += 1
    details.append(f"  {severity} · {rule} · {location['file']}:{location.get('start_line', '?')}")

blocking = counts["HIGH"] + counts["CRITICAL"]
summary = ", ".join(f"{severity}: {count}" for severity, count in counts.items() if count)
print(f"SAST: {len(findings)} achados ({summary or 'nenhum'}), {blocking} bloqueantes.")
for detail in details:
    print(detail)

if blocking:
    sys.exit("SAST reprovado: revise os achados HIGH/CRITICAL.")
print("SAST aprovado: nenhum achado bloqueante.")
