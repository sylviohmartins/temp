"""Structural checker; never proves the truth of evidence or implementation."""
import json,sys
from pathlib import Path
IDS={f"R{i:02}" for i in range(1,67)}
DECISIONS={"IMPLEMENT","REUSE","ADAPT","REJECT","DEFER","BLOCKED"}
STATES={"PENDING","FAILED","PARTIAL","BLOCKED","VALIDATED","REUSED_VALIDATED"}
DONE={"VALIDATED","REUSED_VALIDATED"}
NEG={"REJECT","DEFER","BLOCKED"}
def text(x):return isinstance(x,str) and bool(x.strip()) and x.strip().lower() not in {"todo","tbd","n/a","placeholder","-"}
def check(plan,report):
 errors=[];pending=[]
 def index(rows,label):
  result={}
  if not isinstance(rows,list):errors.append(label+" not a list");return result
  for r in rows:
   if not isinstance(r,dict) or not text(r.get("id")) or r["id"] in result:errors.append(label+" invalid or duplicate ID");continue
   result[r["id"]]=r
  return result
 if not isinstance(plan,dict) or not isinstance(report,dict):return {"errors":["invalid documents"],"pending":[],"complete":False}
 if not text(plan.get("id")) or plan.get("id")!=report.get("plan_id"):errors.append("plan ID mismatch")
 p=index(plan.get("requirements"),"plan");r=index(report.get("requirements"),"report")
 if set(p)!=IDS or set(r)!=IDS:errors.append("requirement coverage mismatch")
 for rid in sorted(IDS & set(p)&set(r)):
  pp,rr=p[rid],r[rid]
  ps=index(pp.get("criteria"),rid+" planned");rs=index(rr.get("criteria"),rid+" observed")
  if not ps or set(ps)!=set(rs):errors.append(rid+" criterion coverage mismatch")
  if rr.get("state") not in STATES:errors.append(rid+" invalid state")
  if rr.get("decision") not in DECISIONS:errors.append(rid+" invalid decision")
  if not all(text(rr.get(k)) for k in ("analysis","reason","evidence","alternative","impact")):errors.append(rid+" missing analysis")
  if rr.get("decision") in NEG:
   if not text(rr.get("next_action")):errors.append(rid+" missing next action")
   if rr.get("state") in DONE:errors.append(rid+" negative decision cannot close requirement")
  if rr.get("state") not in DONE:pending.append(rid)
  for cid in sorted(set(ps)&set(rs)):
   a,b=ps[cid],rs[cid];dec=b.get("decision");state=b.get("state")
   if type(a.get("mandatory")) is not bool:errors.append(rid+"/"+cid+" missing mandatory flag")
   if dec not in DECISIONS or state not in STATES|{"NOT_APPLICABLE"}:errors.append(rid+"/"+cid+" invalid decision/state")
   if not all(text(b.get(k)) for k in ("analysis","reason","evidence","alternative","impact")):errors.append(rid+"/"+cid+" missing analysis")
   if dec in NEG and not text(b.get("next_action")):errors.append(rid+"/"+cid+" missing next action")
   if dec in NEG and state in DONE:errors.append(rid+"/"+cid+" negative decision marked validated")
   if state=="NOT_APPLICABLE" and a.get("mandatory") is not False:errors.append(rid+"/"+cid+" mandatory N/A")
   if state in DONE:
    if not all(text(b.get(k)) for k in ("expected","observed","version")):errors.append(rid+"/"+cid+" missing validation")
    if b.get("version")!=report.get("version"):errors.append(rid+"/"+cid+" stale validation")
   if rr.get("state") in DONE and state not in DONE|{"NOT_APPLICABLE"}:errors.append(rid+"/"+cid+" closed with unfinished criterion")
   if rr.get("state") in DONE and a.get("mandatory") and dec in NEG:errors.append(rid+"/"+cid+" mandatory negative decision")
 if not text(report.get("version")):errors.append("version missing")
 if report.get("security_regression")!="PASS":pending.append("security/regression")
 return {"errors":errors,"pending":pending,"complete":not errors and not pending}
if __name__=="__main__":
 result=check(json.loads(Path(sys.argv[1]).read_text()),json.loads(Path(sys.argv[2]).read_text()))
 print(json.dumps(result,indent=2,ensure_ascii=False))
 raise SystemExit(0 if result["complete"] else 1)
