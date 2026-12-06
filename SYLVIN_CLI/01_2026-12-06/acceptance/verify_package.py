from pathlib import Path
import hashlib,json,re,sys
root=Path(__file__).resolve().parents[1]
manifest=json.loads((root/"MANIFEST.json").read_text())
actual={p.relative_to(root).as_posix():p for p in root.rglob("*") if p.is_file() and p!=root/"MANIFEST.json"}
expected={x["path"]:x for x in manifest["files"]}
errors=[]
if len(expected)!=len(manifest["files"]):errors.append("duplicate paths")
if set(actual)!=set(expected):errors.append("file set differs: "+str(sorted(set(actual)^set(expected))))
for name in sorted(set(actual)&set(expected)):
    b=actual[name].read_bytes(); e=expected[name]
    if len(b)!=e["bytes"] or hashlib.sha256(b).hexdigest()!=e["sha256"]:errors.append("hash/size: "+name)
s=(root/"PROMPT_MESTRE_01.md").read_text()
ids=re.findall(r"^\| (R\d\d) \|",s,re.M)
if ids!=[f"R{i:02}" for i in range(1,67)]:errors.append("requirements mismatch")
for rel in ["agent/OWNERSHIP.json","knowledge/OWNERSHIP.md","agent/FULL_LIFECYCLE.json","acceptance/test_full_lifecycle_catalog.py","upstream/SELECTION.json","upstream/dex-source/go.mod","upstream/dex-source/docs/.vitepress/config.mts","referencia/overview.html","referencia/preview-dark.png","referencia/preview-light.png","referencia/preview-mobile.png","laboratorio/lab.py","agent/START_HERE.md","enterprise-lab/repositories/payments.bundle","enterprise-lab/repositories/orders.bundle","enterprise-lab/evaluate.py","enterprise-lab/evidence/reference-baseline/results.json","knowledge/ENGINEERING_DECISIONS.md","knowledge/TECHNICAL_REFERENCES.md","agent/INPUTS.json","qualification-lab/evidence/engineering-benchmark-notes.md","acceptance/check_decisions.py","protocol-lab/README.md","protocol-lab/registry.py","protocol-lab/test_registry.py","protocol-lab/results.json","qualification-lab/README.md","qualification-lab/candidate.patch","qualification-lab/evaluate.py","qualification-lab/reproduce.sh","qualification-lab/evidence/summary.json","qualification-lab/COVERAGE.md","acceptance/minimum_contract.json","acceptance/check_qualification.py","acceptance/test_qualification.py","agent/SKILLS.json","skills/persuasive-communication/SKILL.md","skills/persuasive-communication/LICENSE","communication-lab/INTEGRATION.md","communication-lab/tests/test_integration.py","skills/intelligent-model-routing/SKILL.md","skills/mission-control/SKILL.md","adaptive-execution-lab/README.md","adaptive-execution-lab/policy.py","adaptive-execution-lab/test_policy.py","adaptive-execution-lab/results.json","skills/agent-task-continuity/SKILL.md","continuity-lab/README.md","continuity-lab/policy.py","continuity-lab/test_policy.py","continuity-lab/results.json","agent/PROFILES.json","native-agent-lab/README.md","native-agent-lab/stage.py","native-agent-lab/preflight.py","native-agent-lab/test_stage.py","native-agent-lab/results.json"]:
    if rel not in actual:errors.append("missing "+rel)
if (root/"upstream/dex.bundle").exists() or (root/"archive").exists():errors.append("obsolete DEX or prompt archive present")
if json.loads((root/"upstream/SELECTION.json").read_text()).get("commit")!="ad97cb577894a37eb9adfe5ef418b7b4fda33758":errors.append("wrong DEX selection")
print(json.dumps({"scope":"package integrity only","files":len(expected),"requirements":len(ids),"errors":errors},ensure_ascii=False,indent=2))
sys.exit(bool(errors))
