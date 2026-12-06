"""Testa o gate SAST sem executar o analisador."""

import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).with_name("check-sast.py")


class SastTests(unittest.TestCase):
    def run_gate(self, report=None, raw=None):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "gl-sast-report.json"
            if raw is not None:
                path.write_text(raw, encoding="utf-8")
            elif report is not None:
                path.write_text(json.dumps(report), encoding="utf-8")
            return subprocess.run(
                [sys.executable, str(SCRIPT), str(path)],
                capture_output=True, text=True, timeout=10,
            )

    def report(self, *findings, status="success"):
        return {"scan": {"type": "sast", "status": status},
                "vulnerabilities": list(findings)}

    def finding(self, severity):
        return {"severity": severity, "location": {"file": "main.go", "start_line": 42},
                "identifiers": [{"type": "semgrep_id", "value": "go-test-rule"}]}

    def test_clean_report_passes(self):
        # Cenário: Aprova análise concluída sem achados.
        result = self.run_gate(self.report())
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("SAST aprovado", result.stdout)

    def test_informational_findings_pass(self):
        # Cenário: Informa achados não bloqueantes com localização.
        for severity in ("MEDIUM", "LOW", "INFO", "UNKNOWN"):
            with self.subTest(severity=severity):
                result = self.run_gate(self.report(self.finding(severity)))
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertIn(f"{severity} · go-test-rule · main.go:42", result.stdout)

    def test_high_and_critical_findings_block(self):
        # Cenário: Reprova cada severidade bloqueante.
        for severity in ("HIGH", "CRITICAL"):
            with self.subTest(severity=severity):
                result = self.run_gate(self.report(self.finding(severity)))
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("1 bloqueantes", result.stdout)
                self.assertIn("SAST reprovado", result.stderr)

    def test_missing_report_blocks(self):
        # Cenário: Não aprova quando o analisador não produz relatório.
        result = self.run_gate()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("ausente", result.stderr)

    def test_invalid_report_blocks(self):
        # Cenário: Rejeita JSON inválido e estruturas incompatíveis.
        for raw in ("{", "null", "[]", "{}"):
            with self.subTest(raw=raw):
                result = self.run_gate(raw=raw)
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("Relatório SAST inválido", result.stderr)

    def test_failed_scan_blocks_even_without_findings(self):
        # Cenário: Não aprova análise incompleta ou malsucedida.
        for status in ("failure", None):
            with self.subTest(status=status):
                result = self.run_gate(self.report(status=status))
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("sem conclusão", result.stderr)

    def test_malformed_findings_block(self):
        # Cenário: Rejeita achados que não podem ser classificados.
        for finding in (None, {}, self.finding("TYPO"),
                        {**self.finding("LOW"), "location": []},
                        {**self.finding("LOW"), "identifiers": [None]}):
            with self.subTest(finding=finding):
                result = self.run_gate(self.report(finding))
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("Relatório SAST inválido", result.stderr)


if __name__ == "__main__":
    unittest.main()
