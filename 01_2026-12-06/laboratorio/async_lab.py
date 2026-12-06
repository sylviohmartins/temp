#!/usr/bin/env python3
"""Isolated durable-job demonstration. No remote services, no real incident writes.
Single worker; explicit restart of interrupted synthetic run; no distributed lease claim.
"""
import json, sqlite3, tempfile, threading, time
from pathlib import Path
ROOT=Path(__file__).resolve().parent
STAGES=('COLLECTING','EXTRACTING','INVESTIGATING','DRAFTING')
class Store:
    def __init__(self,path):
        self.path=path
        with self.connect() as c:
            c.executescript('CREATE TABLE IF NOT EXISTS runs(id TEXT PRIMARY KEY,request_key TEXT UNIQUE,stage INTEGER DEFAULT 0,status TEXT NOT NULL DEFAULT "QUEUED",cancel INTEGER DEFAULT 0); CREATE TABLE IF NOT EXISTS events(seq INTEGER PRIMARY KEY AUTOINCREMENT,run_id TEXT,stage TEXT,UNIQUE(run_id,stage));')
    def connect(self):return sqlite3.connect(self.path,timeout=5)
    def submit(self,rid,key):
        with self.connect() as c:
            c.execute('INSERT OR IGNORE INTO runs(id,request_key) VALUES(?,?)',(rid,key))
            row=c.execute('SELECT id FROM runs WHERE request_key=?',(key,)).fetchone()
            if not row:raise ValueError('run ID conflicts with other request')
            c.execute('INSERT OR IGNORE INTO events(run_id,stage) VALUES(?,?)',(row[0],'QUEUED'))
            return row[0]
    def status(self,rid):
        with self.connect() as c:
            r=c.execute('SELECT status,stage,cancel FROM runs WHERE id=?',(rid,)).fetchone()
            return {'state':r[0],'completed_steps':r[1],'total_steps':len(STAGES),'cancel_requested':bool(r[2])}
    def cancel(self,rid):
        with self.connect() as c:c.execute("UPDATE runs SET cancel=1 WHERE id=? AND status NOT IN ('REVIEW_REQUIRED','CANCELLED')",(rid,))
    def events(self,rid):
        with self.connect() as c:return [r[0] for r in c.execute('SELECT stage FROM events WHERE run_id=? ORDER BY seq',(rid,))]
    def work(self,rid,interrupt_after=None):
        # Only local pure work; real side effects require reconciliation/leases not implemented here.
        while True:
            with self.connect() as c:
                c.execute('BEGIN IMMEDIATE')
                state,stage,cancel=c.execute('SELECT status,stage,cancel FROM runs WHERE id=?',(rid,)).fetchone()
                if state in ('REVIEW_REQUIRED','CANCELLED'):return state
                if cancel:
                    c.execute("UPDATE runs SET status='CANCELLED' WHERE id=?",(rid,));c.execute('INSERT OR IGNORE INTO events(run_id,stage) VALUES(?,?)',(rid,'CANCELLED'));return 'CANCELLED'
                if stage==len(STAGES):
                    c.execute("UPDATE runs SET status='REVIEW_REQUIRED' WHERE id=?",(rid,));c.execute('INSERT OR IGNORE INTO events(run_id,stage) VALUES(?,?)',(rid,'REVIEW_REQUIRED'));return 'REVIEW_REQUIRED'
                current=STAGES[stage]
                c.execute('UPDATE runs SET status=? WHERE id=?',(current,rid));c.execute('INSERT OR IGNORE INTO events(run_id,stage) VALUES(?,?)',(rid,current))
            time.sleep(.12) # synthetic workload only, progress recorded in DB, not decorative UI timer
            with self.connect() as c:c.execute('UPDATE runs SET stage=? WHERE id=? AND stage=?',(stage+1,rid,stage))
            if interrupt_after==stage+1:return 'INTERRUPTED'

def test():
    checks=[]
    def check(n,v):checks.append({'name':n,'passed':bool(v)});print(('PASS ' if v else 'FAIL ')+n)
    with tempfile.TemporaryDirectory() as d:
        path=Path(d)/'jobs.sqlite';s=Store(path)
        rid=s.submit('R1','caseA:snapshot1');check('unique logical request',s.submit('R2','caseA:snapshot1')==rid)
        check('queued persisted',s.status(rid)['state']=='QUEUED')
        worker=threading.Thread(target=s.work,args=(rid,));worker.start();observed=[]
        while worker.is_alive():
            state=s.status(rid)['state']
            if not observed or observed[-1]!=state:observed.append(state)
            time.sleep(.025)
        worker.join();check('async progress observed through separate DB reads',any(x in observed for x in STAGES));check('review required terminal',s.status(rid)['state']=='REVIEW_REQUIRED');check('all steps checkpointed',s.status(rid)['completed_steps']==4);check('ordered events',s.events(rid)==['QUEUED',*STAGES,'REVIEW_REQUIRED'])
        s.submit('R3','caseB:snapshot1');check('simulated interruption',s.work('R3',interrupt_after=2)=='INTERRUPTED');reopened=Store(path);check('checkpoint survives reopen',reopened.status('R3')['completed_steps']==2);check('resume completes',reopened.work('R3')=='REVIEW_REQUIRED');check('no duplicate events on resume',reopened.events('R3')==['QUEUED',*STAGES,'REVIEW_REQUIRED'])
        s.submit('R4','caseC:snapshot1');s.cancel('R4');check('cooperative cancellation',s.work('R4')=='CANCELLED' and s.status('R4')['completed_steps']==0);check('no effect after cancellation',s.events('R4')==['QUEUED','CANCELLED'])
        check('other cases unaffected',s.status(rid)['state']=='REVIEW_REQUIRED')
    result={'mode':'SYNTHETIC_LOCAL','passed':sum(c['passed'] for c in checks),'total':len(checks),'checks':checks,'limitations':['Local SQLite and thread only, one worker per run; no distributed leases, production queue, real connectors or write actions','Interruption simulated at a checkpoint, not process kill or exactly-once guarantee','Progress observed by DB polling, not live web UI']}
    out=ROOT/'output';out.mkdir(exist_ok=True);(out/'async_results.json').write_text(json.dumps(result,indent=2)+'\n');return 0 if all(c['passed'] for c in checks) else 1
if __name__=='__main__':raise SystemExit(test())
