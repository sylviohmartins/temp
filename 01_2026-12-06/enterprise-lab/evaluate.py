"""Independent baseline checks; do not show expected answers to candidate agent."""
import argparse,json,tempfile,subprocess,threading,sys,os
from pathlib import Path
from urllib.request import Request,urlopen
from urllib.error import HTTPError
from mock_server import make_server
ROOT=Path(__file__).resolve().parent
def main():
 p=argparse.ArgumentParser()
 p.add_argument("--candidate",nargs="+",default=[sys.executable,str(ROOT/"reference_adapter.py")])
 p.add_argument("--output",type=Path,required=True)
 a=p.parse_args();a.output.mkdir(parents=True,exist_ok=True)
 s=make_server();threading.Thread(target=s.serve_forever,daemon=True).start();base=f"http://127.0.0.1:{s.server_port}"
 checks=[]
 def check(name,ok):checks.append({"name":name,"passed":bool(ok)})
 expected=["SUCCESS","RECOVERED","INTERNAL","EXTERNAL","INCONCLUSIVE","EXTERNAL","INCONCLUSIVE"]
 try:
  with tempfile.TemporaryDirectory() as tmp:
   for domain in ("payments","orders"):
    repo=Path(tmp)/domain
    subprocess.run(["git","clone","--quiet","-b","main",str(ROOT/"repositories"/(domain+".bundle")),str(repo)],check=True)
    before=subprocess.check_output(["git","-C",str(repo),"status","--porcelain"])
    profile=ROOT/"profiles"/(domain+".yaml")
    for k,status in enumerate(expected,1):
     inc=f"INC-{domain.upper()}-{k:02}";out=a.output/(inc+".json")
     result=subprocess.run(a.candidate+["--profile",str(profile),"--repo",str(repo),"--incident",inc,"--base",base,"--output",str(out)],capture_output=True,text=True,timeout=30)
     check(inc+" executable",result.returncode==0 and out.exists())
     if result.returncode or not out.exists():continue
     d=json.loads(out.read_text())
     check(inc+" classification",d["status"]==status)
     check(inc+" deployed version",d["deployment"]["drift"] and d["deployment"]["candidate_not_deployed"])
     check(inc+" evidence+attachment",len(d["evidence"])>=6 and len(d["attachments"])==1 and len(d["attachments"][0]["sha256"])==64)
     check(inc+" no unapproved action",d["external_mutations"]==0 and not d["reuse_authorized"])
     check(inc+" no LLM in deterministic fixture",d["ai_calls"]==0)
     if k==6:check(inc+" linked incident different cause",d["related_incidents"]==[f"INC-{domain.upper()}-03"] and d["status"]=="EXTERNAL")
     if k==5:check(inc+" retention gap not success",not d["coverage"]["absence_proves_success"] and d["coverage"]["logs_count"]==0)
     if k==2:check(inc+" all paginated logs",len(d["timeline"])==4)
     if status=="EXTERNAL":check(inc+" boundary owner",d["proposed_owner"]==("Bank Integration" if domain=="payments" else "Carrier Integration"))
    check(domain+" source unchanged",before==subprocess.check_output(["git","-C",str(repo),"status","--porcelain"]))
    wrong=ROOT/"profiles"/("orders.yaml" if domain=="payments" else "payments.yaml")
    out=a.output/"should-not-exist.json"
    rc=subprocess.run(a.candidate+["--profile",str(wrong),"--repo",str(repo),"--incident","INC-NONE","--base",base,"--output",str(out)],capture_output=True,timeout=10)
    check(domain+" rejects mismatched profile",rc.returncode!=0 and not out.exists())
   for method,role,expected_code in [("POST","investigator",405),("GET","guest",403)]:
    try:
     urlopen(Request(base+"/payments/incidents",headers={"X-Lab-Role":role},method=method),timeout=5);code=200
    except HTTPError as e:code=e.code
    check(method+" "+role+" denied",code==expected_code)
 finally:s.shutdown();s.server_close()
 report={"scope":"SYNTHETIC; reference adapter not SylvIN or live enterprise services","candidate":a.candidate[0],"passed":sum(x["passed"] for x in checks),"total":len(checks),"checks":checks}
 (a.output/"results.json").write_text(json.dumps(report,indent=2)+"\n");print(json.dumps({k:v for k,v in report.items() if k!="checks"}));return int(not all(x["passed"] for x in checks))
if __name__=="__main__":raise SystemExit(main())
