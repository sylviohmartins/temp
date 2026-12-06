"""Additional minimum-coverage and artifact-integrity gate; not a truth oracle."""
import hashlib,json,sys
from pathlib import Path
from check_decisions import check as decisions
LEVEL={"REVIEW":0,"SYNTHETIC":1,"CANDIDATE":2,"TARGET":3}
DONE={"VALIDATED","REUSED_VALIDATED"}
def digest(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def nonempty(s):return isinstance(s,str) and bool(s.strip()) and s.strip().lower() not in {"todo","tbd","n/a","placeholder"}
def check(contract_path,plan_path,report_path,evidence_root):
 contract=json.loads(contract_path.read_text());plan=json.loads(plan_path.read_text());report=json.loads(report_path.read_text())
 base=decisions(plan,report);errors=list(base["errors"]);pending=list(base["pending"])
 if plan.get("contract_sha256")!=digest(contract_path):errors.append("contract hash mismatch")
 if report.get("plan_sha256")!=digest(plan_path):errors.append("plan hash mismatch")
 if not nonempty(plan.get("target_fingerprint")) or report.get("target_fingerprint")!=plan.get("target_fingerprint"):errors.append("target fingerprint mismatch")
 if report.get("mode") not in {"TARGET","SYNTHETIC"}:errors.append("invalid mode")
 if report.get("mode")!="TARGET":pending.append("not target qualification")
 root=evidence_root.resolve()
 planned={x["id"]:x for x in plan.get("requirements",[]) if isinstance(x,dict) and "id" in x}
 observed={x["id"]:x for x in report.get("requirements",[]) if isinstance(x,dict) and "id" in x}
 verified=set()
 def artifact(e,label):
  if not isinstance(e,dict) or not nonempty(e.get("path")) or not nonempty(e.get("locator")):errors.append(label+" invalid artifact");return
  rel=Path(e["path"])
  if rel.is_absolute() or ".." in rel.parts:errors.append(label+" path escape");return
  f=root/rel
  if any(q.is_symlink() for q in [f,*f.parents] if q!=root and q.is_relative_to(root)):errors.append(label+" symlink");return
  if not f.resolve().is_relative_to(root) or not f.is_file():errors.append(label+" missing file");return
  actual=digest(f)
  if actual!=e.get("sha256") or f.stat().st_size!=e.get("bytes"):errors.append(label+" hash/size mismatch");return
  verified.add(str(rel))
 for req in contract["requirements"]:
  rid=req["id"];p=planned.get(rid,{});rr=observed.get(rid,{})
  pc={x["id"]:x for x in p.get("criteria",[]) if isinstance(x,dict) and "id" in x}
  rc={x["id"]:x for x in rr.get("criteria",[]) if isinstance(x,dict) and "id" in x}
  for x in req["criteria"]:
   cid=x["id"];a=pc.get(cid);b=rc.get(cid)
   if a is None or b is None:errors.append(cid+" minimum criterion omitted");continue
   if a.get("mandatory") is not True or a.get("description")!=x["description"] or a.get("min_level")!=x["min_level"]:errors.append(cid+" minimum changed")
  for cid,b in rc.items():
   if b.get("state") not in DONE:continue
   a=pc.get(cid,{})
   required=LEVEL.get(a.get("min_level"),-1)
   if required<0:errors.append(cid+" invalid planned level");continue
   if report.get("mode")=="SYNTHETIC" and required==3:errors.append(cid+" fixture cannot close target criterion")
   tests=b.get("tests")
   if not isinstance(tests,list):errors.append(cid+" tests missing");continue
   types=set()
   for t in tests:
    if not isinstance(t,dict):errors.append(cid+" invalid test");continue
    kind=t.get("kind");types.add(kind)
    # Negative test can safely run in a candidate sandbox rather than production.
    minlevel=min(required,2) if kind=="NEGATIVE" else required
    if kind not in {"POSITIVE","NEGATIVE"} or LEVEL.get(t.get("level"),-1)<minlevel:errors.append(cid+" test level/kind insufficient")
    if t.get("result")!="PASS" or t.get("version")!=report.get("version"):errors.append(cid+" failed/stale test")
    if not all(nonempty(t.get(k)) for k in ("expected","observed","command","environment")):errors.append(cid+" incomplete test")
    if not isinstance(t.get("artifacts"),list) or not t["artifacts"]:errors.append(cid+" no artifact")
    else:
     for e in t["artifacts"]:artifact(e,cid)
   if types!={"POSITIVE","NEGATIVE"}:errors.append(cid+" missing positive/negative")
 return {"errors":errors,"pending":pending,"artifacts_verified":len(verified),"complete":not errors and not pending and base["complete"],"scope":"structural and artifact integrity only; independent semantic review mandatory"}
if __name__=="__main__":
 if len(sys.argv)!=4:raise SystemExit("usage: check_qualification.py plan.json report.json evidence_dir")
 c=Path(__file__).with_name("minimum_contract.json")
 result=check(c,Path(sys.argv[1]),Path(sys.argv[2]),Path(sys.argv[3]))
 print(json.dumps(result,indent=2,ensure_ascii=False));raise SystemExit(0 if result["complete"] else 1)
