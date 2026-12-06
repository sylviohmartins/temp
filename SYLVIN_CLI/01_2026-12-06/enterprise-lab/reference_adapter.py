"""Executable test oracle-independent reference adapter. NOT the SylvIN CLI."""
import argparse,json,hashlib,subprocess
from pathlib import Path
from urllib.parse import urlencode,urlparse
from urllib.request import Request,urlopen
def inspect(profile,repo,incident,base):
 p=json.loads(Path(profile).read_text());repo=Path(repo)
 if urlparse(base).hostname!="127.0.0.1":raise ValueError("fixture only")
 if not p["policy"]["read_only"] or p["network"]["mutations"]:raise ValueError("read only")
 graph=json.loads((repo/p["architecture"]).read_text())
 if graph["domain"]!=p["domain"] or graph["team"]!=p["assignment_group"]:raise ValueError("profile/repository mismatch")
 nodes={n["id"]:n for n in graph["nodes"]}
 if len(nodes)!=len(graph["nodes"]) or any(e[k] not in nodes for e in graph["edges"] for k in ("from","to")):raise ValueError("invalid graph")
 ev=[]
 def get(resource,raw=False,**q):
  url=base.rstrip("/")+"/"+p["domain"]+"/"+resource+"?"+urlencode(q)
  with urlopen(Request(url,headers={"X-Lab-Role":"investigator"}),timeout=5) as response:b=response.read(p["policy"]["max_attachment_bytes"]+1)
  if len(b)>p["policy"]["max_attachment_bytes"]:raise ValueError("response limit")
  ev.append({"id":"E"+str(len(ev)+1),"source":resource,"query":q,"sha256":hashlib.sha256(b).hexdigest(),"bytes":len(b)})
  return b if raw else json.loads(b)
 def pages(resource,**q):
  rows=[];cursor="0";seen=set()
  for _ in range(p["policy"]["max_pages"]):
   if cursor in seen:raise ValueError("repeated cursor")
   seen.add(cursor);page=get(resource,cursor=cursor,limit=2,**q);rows+=page["items"];cursor=page["next_cursor"]
   if cursor is None:return rows
  raise ValueError("pagination exhausted")
 def git(*args):return subprocess.check_output(["git","-C",str(repo),*args],text=True,timeout=5).strip()
 rows=pages("incidents",number=incident)
 if len(rows)!=1:raise ValueError("incident missing/ambiguous")
 inc=rows[0]
 if inc["assignment_group"]!=p["assignment_group"]:raise ValueError("group mismatch")
 related=pages("incidents",number=inc["parent_incident"]) if inc["parent_incident"] else []
 attachments=[{"id":i,"sha256":hashlib.sha256(get("attachment/"+i,raw=True)).hexdigest()} for i in inc["attachment_ids"]]
 dep=get("deployment");ret=get("retention")
 actual=git("rev-parse",dep["deployed_commit"]+"^{commit}")
 main=git("rev-parse","main");develop=git("rev-parse","origin/develop")
 if main!=dep["main_commit"] or develop!=dep["develop_commit"]:raise ValueError("fixture refs mismatch")
 source=git("show",actual+":src/processor.py")
 ev.append({"id":"E"+str(len(ev)+1),"source":"git deployed source","sha256":hashlib.sha256(source.encode()).hexdigest(),"commit":actual})
 logs=pages("logs",correlation_id=inc["correlation_id"]);mesh=pages("mesh",correlation_id=inc["correlation_id"])
 ledger=get("ledger",correlation_id=inc["correlation_id"])["rows"]
 if any(x["service"] not in nodes for x in logs):raise ValueError("unknown architecture component")
 terminal=any(x["event"]==graph["terminal_event"] and nodes[x["service"]]["role"]=="terminal" for x in logs)
 success_ledger=ledger==[{"state":"COMPLETED"}]
 errors=[x for x in logs if x["level"]=="error"]
 external=[x for x in errors if nodes[x["service"]]["role"]=="external"]
 if terminal!=success_ledger:status="INCONCLUSIVE"
 elif terminal:status="RECOVERED" if errors else "SUCCESS"
 elif external:status="EXTERNAL"
 elif errors:status="INTERNAL"
 else:status="INCONCLUSIVE"
 owner=nodes[external[-1]["service"]]["owner"] if status=="EXTERNAL" else graph["team"] if status=="INTERNAL" else None
 return {"incident":incident,"domain":p["domain"],"status":status,"proposed_owner":owner,"deployment":{"main":main,"develop":develop,"actual":actual,"drift":actual!=main,"candidate_not_deployed":actual!=develop},"architecture_nodes":list(nodes),"related_incidents":[x["number"] for x in related],"reuse_authorized":False,"attachments":attachments,"timeline":logs,"mesh":mesh,"ledger":ledger,"coverage":{"retention":ret,"logs_count":len(logs),"absence_proves_success":False},"evidence":ev,"external_mutations":0,"ai_calls":0,"customer_draft":{"status":status,"next_step":"Human review required."},"adapter_kind":"REFERENCE_FIXTURE_ONLY"}
if __name__=="__main__":
 p=argparse.ArgumentParser();p.add_argument("--profile",required=True);p.add_argument("--repo",required=True);p.add_argument("--incident",required=True);p.add_argument("--base",required=True);p.add_argument("--output",required=True);a=p.parse_args()
 out=inspect(a.profile,a.repo,a.incident,a.base);Path(a.output).write_text(json.dumps(out,indent=2)+"\n")
