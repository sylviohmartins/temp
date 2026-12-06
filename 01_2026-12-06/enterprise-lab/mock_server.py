"""Loopback-only synthetic HTTP service, NOT an AWS/ServiceNow/Datadog emulator."""
import argparse,json,sqlite3
from pathlib import Path
from http.server import ThreadingHTTPServer,BaseHTTPRequestHandler
from urllib.parse import urlparse,parse_qs
ROOT=Path(__file__).resolve().parent
def make_server(port=0):
 class Handler(BaseHTTPRequestHandler):
  def log_message(self,*args): pass
  def reply(self,code,payload,content="application/json"):
   b=json.dumps(payload).encode() if content=="application/json" else payload
   self.send_response(code);self.send_header("Content-Type",content);self.send_header("Content-Length",str(len(b)));self.end_headers();self.wfile.write(b)
  def do_POST(self): self.reply(405,{"error":"read-only fixture"})
  do_PATCH=do_PUT=do_DELETE=do_POST
  def do_GET(self):
   p=urlparse(self.path);q=parse_qs(p.query);parts=p.path.strip("/").split("/")
   if len(parts)<2 or parts[0] not in ("payments","orders"):return self.reply(404,{"error":"unknown domain"})
   domain,resource=parts[:2];d=ROOT/"fixtures"/domain
   if self.headers.get("X-Lab-Role")!="investigator":return self.reply(403,{"error":"fixture ACL"})
   def load(n):return json.loads((d/(n+".json")).read_text())
   if resource=="incidents":
    rows=load("incidents")
    if "number" in q:rows=[x for x in rows if x["number"]==q["number"][0]]
   elif resource=="logs":
    rows=[x for x in load("logs") if x["correlation_id"]==q.get("correlation_id",[""])[0]]
   elif resource=="mesh":
    rows=[x for x in load("mesh") if x["correlation_id"]==q.get("correlation_id",[""])[0]]
   elif resource in ("deployment","retention"):return self.reply(200,load(resource))
   elif resource=="attachment" and len(parts)==3:
    if not any(parts[2] in x["attachment_ids"] for x in load("incidents")):return self.reply(404,{"error":"unknown attachment"})
    return self.reply(200,(d/"attachments"/(parts[2]+".txt")).read_bytes(),"text/plain")
   elif resource=="ledger":
    with sqlite3.connect("file:"+str(d/"ledger.sqlite")+"?mode=ro",uri=True) as db:
     rows=db.execute("select state from ledger where correlation_id=?",(q.get("correlation_id",[""])[0],)).fetchall()
    return self.reply(200,{"rows":[{"state":x[0]} for x in rows],"source":"SQLite read-only fixture, not Athena"})
   else:return self.reply(404,{"error":"unknown resource"})
   try:offset=int(q.get("cursor",["0"])[0]);limit=int(q.get("limit",["2"])[0]);assert offset>=0 and 1<=limit<=2
   except (ValueError,AssertionError):return self.reply(400,{"error":"invalid pagination"})
   return self.reply(200,{"items":rows[offset:offset+limit],"next_cursor":str(offset+limit) if offset+limit<len(rows) else None})
 return ThreadingHTTPServer(("127.0.0.1",port),Handler)
if __name__=="__main__":
 p=argparse.ArgumentParser();p.add_argument("--port",type=int,default=8765);a=p.parse_args()
 s=make_server(a.port);print("http://127.0.0.1:"+str(s.server_port),flush=True);s.serve_forever()
