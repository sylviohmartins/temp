"""SQLite reference laboratory, not distributed production allocator."""
import sqlite3,re,json,hashlib
from contextlib import closing
from datetime import datetime,timezone,date
from zoneinfo import ZoneInfo
MAX=9999999999
def make_protocol(day,seq):
 if not re.fullmatch(r"[0-9]{8}",day):raise ValueError("date")
 date.fromisoformat(day[:4]+"-"+day[4:6]+"-"+day[6:])
 if type(seq) is not int or not 1<=seq<=MAX:raise ValueError("sequence")
 body=day+f"{seq:010d}"
 return body+f"{98-int(body+'00')%97:02d}"
def validate(value):
 if not isinstance(value,str):return False
 if re.fullmatch(r"[0-9]{8}\.[0-9]{10}-[0-9]{2}",value):value=value.replace(".","").replace("-","")
 if not re.fullmatch(r"[0-9]{20}",value):return False
 try:return make_protocol(value[:8],int(value[8:18]))==value
 except ValueError:return False
def init(path):
 with closing(sqlite3.connect(path)) as c, c:
  c.executescript("CREATE TABLE IF NOT EXISTS counter (id INTEGER PRIMARY KEY CHECK(id=1), high INTEGER NOT NULL); INSERT OR IGNORE INTO counter VALUES(1,0); CREATE TABLE IF NOT EXISTS records (seq INTEGER UNIQUE NOT NULL, protocol TEXT PRIMARY KEY, request_key TEXT UNIQUE NOT NULL, fingerprint TEXT NOT NULL, kind TEXT NOT NULL, parent TEXT REFERENCES records(protocol), scope TEXT NOT NULL, created_at TEXT NOT NULL, state TEXT NOT NULL);")
def issue(path,key,kind,scope,parent=None,now=None):
 if kind not in ("case","run") or not key or not scope:raise ValueError("request")
 if (kind=="case")!=(parent is None):raise ValueError("parent")
 fp=hashlib.sha256(json.dumps([kind,scope,parent],separators=(",",":")).encode()).hexdigest()
 with closing(sqlite3.connect(path,timeout=30,isolation_level=None)) as c, c:
  c.execute("PRAGMA foreign_keys=ON")
  c.execute("BEGIN IMMEDIATE")
  old=c.execute("SELECT protocol,fingerprint FROM records WHERE request_key=?",(key,)).fetchone()
  if old:
   if old[1]!=fp:raise ValueError("idempotency conflict")
   c.commit();return old[0]
  if parent is not None and c.execute("SELECT kind,scope FROM records WHERE protocol=?",(parent,)).fetchone()!=("case",scope):raise ValueError("invalid parent/scope")
  seq=c.execute("SELECT high FROM counter WHERE id=1").fetchone()[0]+1
  stamp=now or datetime.now(timezone.utc)
  if stamp.tzinfo is None:raise ValueError("timezone required")
  protocol=make_protocol(stamp.astimezone(ZoneInfo("America/Sao_Paulo")).strftime("%Y%m%d"),seq)
  c.execute("UPDATE counter SET high=? WHERE id=1",(seq,))
  c.execute("INSERT INTO records (seq,protocol,request_key,fingerprint,kind,parent,scope,created_at,state) VALUES(?,?,?,?,?,?,?,?,?)",(seq,protocol,key,fp,kind,parent,scope,stamp.astimezone(timezone.utc).isoformat(),"ISSUED"))
  c.commit();return protocol
