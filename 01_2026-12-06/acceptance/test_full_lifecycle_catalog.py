"""Validate condensed planning input only; no runtime or external effects."""
import json
import unittest
from pathlib import Path
ROOT = Path(__file__).resolve().parents[1]
CAT = json.loads((ROOT / "agent/FULL_LIFECYCLE.json").read_text(encoding="utf-8"))
CONTRACT = json.loads((ROOT / "acceptance/minimum_contract.json").read_text(encoding="utf-8"))
class FullLifecycle(unittest.TestCase):
    def test_counts_and_unique_names(self):
        for key, field, count in (("profiles", "source", 21), ("domain_skills", "source_skill", 38), ("cross_cutting", "source", 5)):
            self.assertEqual(len(CAT[key]), count)
            self.assertEqual(len({x[field] for x in CAT[key]}), count)
        self.assertEqual(sum(len(x["competencies"]) for x in CAT["domain_skills"]), 226)
        self.assertEqual(len(CAT["workflows"]), 18)
    def test_dags_and_references(self):
        profiles = {x["source"] for x in CAT["profiles"]}
        skills = {x["source_skill"] for x in CAT["domain_skills"]}
        for x in CAT["domain_skills"]:
            self.assertIn(x["source_profile"], profiles)
        for w in CAT["workflows"].values():
            seen = set()
            self.assertTrue(w["source_gates"])
            for t in w["tasks"]:
                self.assertIn(t["skill"], skills)
                self.assertNotIn(t["id"], seen)
                self.assertTrue(set(t["depends_on"]) <= seen)
                seen.add(t["id"])
    def test_policy(self):
        self.assertEqual(CAT["status"], "PLANNED_NOT_EXECUTED")
        self.assertEqual(CAT["policy"]["max_workers"], 2)
        self.assertFalse(CAT["policy"]["nested_workers"])
        self.assertTrue(CAT["policy"]["root_coordinator"])
    def test_contract(self):
        c = {x["id"]: x for r in CONTRACT["requirements"] for x in r["criteria"]}
        self.assertEqual(len(CONTRACT["requirements"]), 66)
        self.assertEqual(len(c), 166)
        for key in ("R01.3","R60.3","R61.6","R61.7","R65.4","R66.6"):
            self.assertTrue(c[key]["mandatory"])
        self.assertEqual(c["R61.7"]["min_level"], "TARGET")
        self.assertEqual(c["R66.6"]["min_level"], "TARGET")
    def test_ownership(self):
        o = json.loads((ROOT / "agent/OWNERSHIP.json").read_text(encoding="utf-8"))
        self.assertEqual(o["status"], "PLANNED_NOT_EXECUTED")
        self.assertTrue(o["local_integration"]["independent_git"])
        self.assertFalse(o["distribution"]["separate_docs_repo"])
        self.assertFalse(o["security"]["profile_grants_authorization"])
        self.assertTrue(o["security"]["runtime_enforces_trusted_policy"])
        self.assertIn("agent_skills", o["repositories"]["brain"]["owns"])
        self.assertIn("domain_profiles", o["repositories"]["brain"]["owns"])
        self.assertNotIn("agent_skills", o["repositories"]["cli"]["owns"])
        self.assertIn("authorization_enforcement", o["repositories"]["cli"]["owns"])
        self.assertFalse(set(o["repositories"]["brain"]["owns"]) & set(o["repositories"]["cli"]["owns"]))
        criteria = {x["id"]: x for r in CONTRACT["requirements"] for x in r["criteria"]}
        for key in o["acceptance"]:
            self.assertTrue(criteria[key]["mandatory"])
if __name__ == "__main__":
    unittest.main()
