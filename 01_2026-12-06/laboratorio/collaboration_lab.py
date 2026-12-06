#!/usr/bin/env python3
"""Synthetic local contract tests; no AWS, ServiceNow, LLM or corporate data."""
import concurrent.futures as cf
import hashlib, json, math, sqlite3, tempfile, threading
from pathlib import Path
from collections import deque

ROOT=Path(__file__).resolve().parent

def digest(x):
    return hashlib.sha256(json.dumps(x,sort_keys=True,separators=(',',':')).encode()).hexdigest()

class Coordinator:
    # One SQLite database, one trusted synthetic clock. BEGIN IMMEDIATE serializes admissions.
    # A distributed adapter must independently validate clock skew, fencing and side-effect sinks.
    def __init__(self,path):
        self.path=path
        with self.connect() as c:
            c.executescript('''CREATE TABLE IF NOT EXISTS cases(id TEXT PRIMARY KEY,scope TEXT NOT NULL,incident TEXT NOT NULL,UNIQUE(scope,incident));
            CREATE TABLE IF NOT EXISTS runs(id INTEGER PRIMARY KEY AUTOINCREMENT,case_id TEXT NOT NULL,snapshot TEXT NOT NULL,actor TEXT NOT NULL,state TEXT NOT NULL,worker TEXT,epoch INTEGER DEFAULT 0,expiry INTEGER DEFAULT 0,budget INTEGER NOT NULL,spent INTEGER DEFAULT 0,FOREIGN KEY(case_id) REFERENCES cases(id));
            CREATE UNIQUE INDEX IF NOT EXISTS one_active ON runs(case_id) WHERE state IN ('QUEUED','RUNNING');
            CREATE TABLE IF NOT EXISTS audit(id INTEGER PRIMARY KEY AUTOINCREMENT,run_id INTEGER,actor TEXT,event TEXT);
            CREATE TABLE IF NOT EXISTS reservations(run_id INTEGER,step TEXT,cost INTEGER,PRIMARY KEY(run_id,step));''')
    def connect(self):
        c=sqlite3.connect(self.path,timeout=15);c.row_factory=sqlite3.Row;c.execute('PRAGMA foreign_keys=ON');return c
    def admit(self,scope,incident,snapshot,actor,allowed,force=False,budget=10):
        if not allowed: return {'status':'DENIED'}
        caseid='CASE-'+digest([scope,incident])[:24]
        with self.connect() as c:
            c.execute('BEGIN IMMEDIATE')
            c.execute('INSERT OR IGNORE INTO cases VALUES(?,?,?)',(caseid,scope,incident))
            r=c.execute("SELECT * FROM runs WHERE case_id=? AND state IN ('QUEUED','RUNNING')",(caseid,)).fetchone()
            if r:
                c.execute('INSERT INTO audit(run_id,actor,event) VALUES(?,?,?)',(r['id'],actor,'FOLLOW' if r['snapshot']==snapshot else 'STALE_INPUT_FOLLOW'))
                return {'status':'FOLLOW' if r['snapshot']==snapshot else 'INPUT_CHANGED_ACTIVE','run_id':r['id'],'case_id':caseid,'initiator':r['actor']}
            r=c.execute("SELECT * FROM runs WHERE case_id=? AND snapshot=? AND state='COMPLETE' ORDER BY id DESC LIMIT 1",(caseid,snapshot)).fetchone()
            if r and not force:return {'status':'REVIEW_EXISTING','run_id':r['id'],'case_id':caseid}
            cur=c.execute("INSERT INTO runs(case_id,snapshot,actor,state,budget) VALUES(?,?,?,'QUEUED',?)",(caseid,snapshot,actor,budget));rid=cur.lastrowid
            c.execute('INSERT INTO audit(run_id,actor,event) VALUES(?,?,?)',(rid,actor,'SUBMIT'))
            return {'status':'CREATED','run_id':rid,'case_id':caseid}
    def claim(self,rid,worker,now,ttl):
        with self.connect() as c:
            c.execute('BEGIN IMMEDIATE')
            n=c.execute("UPDATE runs SET worker=?,epoch=epoch+1,expiry=?,state='RUNNING' WHERE id=? AND (state='QUEUED' OR (state='RUNNING' AND expiry<=?))",(worker,now+ttl,rid,now)).rowcount
            return c.execute('SELECT epoch FROM runs WHERE id=?',(rid,)).fetchone()[0] if n else None
    def heartbeat(self,rid,worker,epoch,now,ttl):
        with self.connect() as c:return c.execute("UPDATE runs SET expiry=? WHERE id=? AND worker=? AND epoch=? AND state='RUNNING' AND expiry>?",(now+ttl,rid,worker,epoch,now)).rowcount==1
    def reserve(self,rid,worker,epoch,step,cost,now):
        if type(cost) is not int or cost<=0:return 'INVALID_COST'
        with self.connect() as c:
            c.execute('BEGIN IMMEDIATE')
            r=c.execute("SELECT * FROM runs WHERE id=? AND worker=? AND epoch=? AND state='RUNNING' AND expiry>?",(rid,worker,epoch,now)).fetchone()
            if not r:return 'STALE'
            if c.execute('SELECT 1 FROM reservations WHERE run_id=? AND step=?',(rid,step)).fetchone():return 'ALREADY_RESERVED_RECONCILE'
            if r['spent']+cost>r['budget']:return 'BUDGET'
            c.execute('INSERT INTO reservations VALUES(?,?,?)',(rid,step,cost));c.execute('UPDATE runs SET spent=spent+? WHERE id=?',(cost,rid));return 'RESERVED'
    def finish(self,rid,worker,epoch,now):
        with self.connect() as c:return c.execute("UPDATE runs SET state='COMPLETE' WHERE id=? AND worker=? AND epoch=? AND state='RUNNING' AND expiry>?",(rid,worker,epoch,now)).rowcount==1
    def count(self):
        with self.connect() as c:return c.execute('SELECT count(*) FROM runs').fetchone()[0]
    def events(self,rid):
        with self.connect() as c:return [dict(r) for r in c.execute('SELECT actor,event FROM audit WHERE run_id=? ORDER BY id',(rid,))]

# Directed relationship traversal, only records within authorized scope; relation != proven shared cause.
def related(start,records,scope,max_nodes=20,max_depth=4):
    q=deque([(start,0)]);visited=set();found=[];gaps=[]
    while q:
        node,depth=q.popleft()
        if node in visited:continue
        if len(visited)>=max_nodes:gaps.append('NODE_LIMIT');break
        visited.add(node)
        r=records.get(node)
        if not r or r['scope']!=scope:gaps.append('UNAVAILABLE_OR_RESTRICTED');continue
        found.append(node)
        for dest in r['links']:
            if dest in visited:continue
            if depth>=max_depth:gaps.append('DEPTH_LIMIT')
            else:q.append((dest,depth+1))
    return {'accessible':found,'gaps':sorted(set(gaps))}

def reuse(prior,current):
    # Small synthetic gate; signature similarity only nominates a candidate.
    if not prior.get('approved') or prior.get('revoked'):return 'REVIEW_REQUIRED'
    fields=('scope','service','signature','deployed_version','rule_version')
    if any(not prior.get(k) or prior[k]!=current.get(k) for k in fields):return 'REVIEW_REQUIRED'
    if not current.get('fresh_evidence') or not current.get('preconditions') or current.get('contradiction'):return 'REVIEW_REQUIRED'
    if current.get('terminal_success'):return 'REUSE_EXPLANATION'
    return 'PROPOSE_WORKAROUND_ONLY'

def central_draft(case):
    # No free text from logs/notes, technical evidence only in internal report.
    templates={'RECOVERED':'Identificamos uma falha temporária no processamento. O processamento foi concluído posteriormente.',
               'SUCCESS_CONFIRMED':'Confirmamos a conclusão do processamento referente à solicitação.',
               'INCONCLUSIVE':'Ainda não foi possível confirmar o resultado do processamento. A análise necessita de informações adicionais.'}
    state=case['state'] if case.get('terminal_evidence') else 'INCONCLUSIVE'
    if state not in templates:state='INCONCLUSIVE'
    return {'audience':'central','mode':'DRAFT_ONLY','text':templates[state],'attachments':[],'internal_case_ref':case['id']}

def metrics(samples):
    # Nearest-rank percentiles from raw synthetic request durations; not averages of percentiles.
    durations=sorted(r['ms'] for r in samples);n=len(durations)
    if not n:return {'status':'INSUFFICIENT'}
    if any(not math.isfinite(x) or x<0 for x in durations):return {'status':'INVALID'}
    def q(p):return durations[math.ceil(p*n)-1]
    return {'status':'OK','n':n,'p50_ms':q(.50),'p95_ms':q(.95),'p99_ms':q(.99),'error_rate':sum(r['error'] for r in samples)/n,'logs_per_request':sum(r['logs'] for r in samples)/n}

def main():
    checks=[]
    def check(name,ok):checks.append({'name':name,'passed':bool(ok)});print(('PASS ' if ok else 'FAIL ')+name)
    with tempfile.TemporaryDirectory() as d:
        store=Coordinator(Path(d)/'coord.sqlite');barrier=threading.Barrier(12)
        def start(i):barrier.wait(timeout=10);return store.admit('A:prd:sn','INC001','v1',f'actor-{i}',True)
        with cf.ThreadPoolExecutor(max_workers=12) as pool:results=list(pool.map(start,range(12)))
        rid=results[0]['run_id'];cid=results[0]['case_id']
        check('12 simultaneous admissions: exactly one new local run',sum(x['status']=='CREATED' for x in results)==1 and store.count()==1)
        check('11 followers same run',len({x['run_id'] for x in results})==1 and sum(x['status']=='FOLLOW' for x in results)==11)
        check('initiator and all requesters recorded',len({e['actor'] for e in store.events(rid)})==12)
        check('unauthorized requester gets no case or actor',store.admit('A:prd:sn','INC001','v1','outsider',False)=={'status':'DENIED'})
        changed=store.admit('A:prd:sn','INC001','v2','pm',True);check('new snapshot does not launch duplicate active run',changed['status']=='INPUT_CHANGED_ACTIVE' and changed['run_id']==rid)
        check('distinct project cannot share case',store.admit('B:prd:sn','INC001','v1','other',True)['case_id']!=cid)
        check('distinct environment cannot share case',store.admit('A:qas:sn','INC001','v1','tester',True)['case_id']!=cid)
        check('different incident gets separate case',store.admit('A:prd:sn','INC002','v1','pm',True)['case_id']!=cid)
        e1=store.claim(rid,'worker-a',100,10);check('worker claim',e1==1)
        check('live lease prevents second claim',store.claim(rid,'worker-b',105,10) is None)
        check('heartbeat extends lease',store.heartbeat(rid,'worker-a',e1,106,10))
        check('extended lease honored',store.claim(rid,'worker-b',111,10) is None)
        check('budget reservation once',store.reserve(rid,'worker-a',e1,'model-step',6,112)=='RESERVED')
        check('uncertain repeated step reconciles, no extra reservation',store.reserve(rid,'worker-a',e1,'model-step',6,112)=='ALREADY_RESERVED_RECONCILE')
        check('budget exhaustion blocks new step',store.reserve(rid,'worker-a',e1,'other-step',5,112)=='BUDGET')
        check('negative budget rejected',store.reserve(rid,'worker-a',e1,'bad',-1,112)=='INVALID_COST')
        e2=store.claim(rid,'worker-b',117,10);check('expired lease takeover with increasing epoch',e2==2)
        check('old worker cannot finish',not store.finish(rid,'worker-a',e1,118))
        check('old worker cannot heartbeat',not store.heartbeat(rid,'worker-a',e1,118,10))
        check('old worker cannot reserve AI step',store.reserve(rid,'worker-a',e1,'stale',1,118)=='STALE')
        check('new worker retains reservation ledger',store.reserve(rid,'worker-b',e2,'model-step',6,118)=='ALREADY_RESERVED_RECONCILE')
        check('valid current worker finishes',store.finish(rid,'worker-b',e2,118))
        check('completed run returned for review, not automatic closure',store.admit('A:prd:sn','INC001','v1','pm',True)['status']=='REVIEW_EXISTING')
        new=store.admit('A:prd:sn','INC001','v2','pm',True);check('updated snapshot permits new run on same case',new['status']=='CREATED' and new['case_id']==cid and new['run_id']!=rid)
    rec={'I1':{'scope':'A','links':['P1','I2','SECRET','MISSING']},'I2':{'scope':'A','links':['I1']},'P1':{'scope':'A','links':['I2']},'SECRET':{'scope':'B','links':['I9']}}
    graph=related('I1',rec,'A');check('cycles terminate; related incident and problem found',set(graph['accessible'])=={'I1','I2','P1'})
    check('ACL/missing related records explicit, no inaccessible record disclosed','UNAVAILABLE_OR_RESTRICTED' in graph['gaps'] and 'SECRET' not in graph['accessible'])
    check('bounded traversal', 'DEPTH_LIMIT' in related('I1',rec,'A',max_depth=0)['gaps'])
    check('bounded node count','NODE_LIMIT' in related('I1',rec,'A',max_nodes=1)['gaps'])
    prior={'scope':'A','service':'mock','signature':'E42','deployed_version':'1','rule_version':'2','approved':True}
    current={**prior,'fresh_evidence':True,'preconditions':True,'terminal_success':True}
    check('known problem with fresh success supports explanation reuse',reuse(prior,current)=='REUSE_EXPLANATION')
    check('same signature different deploy demands review',reuse(prior,{**current,'deployed_version':'3'})=='REVIEW_REQUIRED')
    check('old evidence alone not enough',reuse(prior,{**current,'fresh_evidence':False})=='REVIEW_REQUIRED')
    check('contradiction prevents reuse',reuse(prior,{**current,'contradiction':True})=='REVIEW_REQUIRED')
    check('cross-scope reuse blocked',reuse(prior,{**current,'scope':'B'})=='REVIEW_REQUIRED')
    check('revoked knowledge blocked',reuse({**prior,'revoked':True},current)=='REVIEW_REQUIRED')
    check('active problem suggests workaround only',reuse(prior,{**current,'terminal_success':False})=='PROPOSE_WORKAROUND_ONLY')
    check('unvalidated preconditions block workaround',reuse(prior,{**current,'preconditions':False})=='REVIEW_REQUIRED')
    case={'id':'CASE-FICTICIO','state':'RECOVERED','terminal_evidence':True,'technical':'PRIVATE STACK TOKEN SYNTHETIC-CANARY'}
    draft=central_draft(case);check('central draft distinct from technical material','SYNTHETIC-CANARY' not in draft['text'] and draft['attachments']==[] and draft['mode']=='DRAFT_ONLY')
    check('no terminal evidence prevents false success','Ainda não' in central_draft({**case,'terminal_evidence':False})['text'])
    check('internal correlation retained without exposing ID in central text',draft['internal_case_ref']==case['id'] and case['id'] not in draft['text'])
    baseline=metrics([{'ms':100,'error':False,'logs':2} for _ in range(100)])
    degraded=metrics([{'ms':100 if i<90 else 1000,'error':i>=95,'logs':20} for i in range(100)])
    check('raw samples detect tail latency not hidden by median',degraded['p50_ms']==baseline['p50_ms']==100 and degraded['p95_ms']==1000)
    check('rate uses correct denominator',degraded['error_rate']==.05 and baseline['error_rate']==0)
    check('logs per request detects amplification',degraded['logs_per_request']==10*baseline['logs_per_request'])
    check('empty metrics not zero or success',metrics([])=={'status':'INSUFFICIENT'})
    check('negative duration rejected',metrics([{'ms':-1,'error':False,'logs':0}])=={'status':'INVALID'})
    out={'mode':'SYNTHETIC_LOCAL','passed':sum(c['passed'] for c in checks),'total':len(checks),'checks':checks,'metrics_fixture':{'baseline':baseline,'degraded':degraded},'limits':['Local SQLite transactions and simulated trusted clock; no distributed/DynamoDB validation, real identity, production data, remote actions or LLM','Budget reservations are synthetic units, not tokens/currency; uncertain model dispatch requires reconciliation','Relationship/knowledge/response gates are narrow fixtures, not proof of ServiceNow semantics or real diagnosis','No actual log-cost measurement, JVM dump analysis, external metrics or portal integration']}
    (ROOT/'output').mkdir(exist_ok=True);(ROOT/'output'/'collaboration_results.json').write_text(json.dumps(out,ensure_ascii=False,indent=2)+'\n')
    return 0 if out['passed']==out['total'] else 1
if __name__=='__main__':raise SystemExit(main())
