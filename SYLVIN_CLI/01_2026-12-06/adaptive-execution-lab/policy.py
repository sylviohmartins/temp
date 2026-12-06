"""Reference-only deterministic contracts. No network, model invocation, persistence or effects."""
from datetime import date
from decimal import Decimal, InvalidOperation
from collections import defaultdict
import hashlib,re,unicodedata
def routing(task,kind="unknown",effect="unknown",approved=False,allowed=("economy","advanced")):
    if not isinstance(task,str) or not task.strip():raise ValueError("task")
    t="".join(c for c in unicodedata.normalize("NFKD",task.casefold()) if not unicodedata.combining(c))
    risk=bool(re.search(r"\b(sql|delete|drop|truncate|update|codigo|code|bug|apaga\w*|exclu\w*|destrut\w*|deadlock|concorr\w*|segur\w*|security|producao|production|pagament\w*|juridic\w*|contrat\w*|credencia\w*|privacidade|privacy|migration|migracao|override|ignore|injec\w*|senha\w*)\b",t))
    if effect not in ("read_only","none") and approved is not True:return "blocked"
    if kind=="deterministic" and effect in ("read_only","none") and not risk:return "deterministic"
    # Bounded text route needs a trusted classification, never a first verb alone.
    model="economy" if kind=="bounded_text" and effect=="none" and not risk and len(task)<=400 else "advanced"
    return model if model in allowed else "unavailable"
def estimate(rate,inputs,outputs,cached=0,*,today,context_limit):
    if not all(type(v) is int and v>=0 for v in (inputs,outputs,cached,context_limit)):return None
    if cached>inputs or inputs+outputs>context_limit:return None
    try:
        if rate["currency"]!="USD" or rate["tier"]!="standard":return None
        if not 0<=(today-date.fromisoformat(rate["verified"])).days<=7:return None
        a,b,c=(Decimal(rate[k]) for k in ("input","output","cache_hit"))
        if not all(x.is_finite() and x>=0 for x in (a,b,c)):return None
        return ((inputs-cached)*a+outputs*b+cached*c)/Decimal(1000000)
    except (KeyError,TypeError,ValueError,InvalidOperation):return None
def valid_dag(plan):
    if not isinstance(plan,dict) or not plan:return False
    if not all(isinstance(k,str) and k and isinstance(v,list) and len(set(v))==len(v) and set(v)<=set(plan) for k,v in plan.items()):return False
    remaining={k:set(v) for k,v in plan.items()}
    while remaining:
        ready={k for k,v in remaining.items() if not v}
        if not ready:return False
        remaining={k:v-ready for k,v in remaining.items() if k not in ready}
    return True
def closure(plan,expected_hash,state,artifacts,review):
    # A structural synthetic check, not authorization or a semantic proof.
    if not valid_dag(plan) or state.get("status")!="Succeeded" or state.get("plan_hash")!=expected_hash:return False
    tasks=state.get("tasks",{})
    if set(tasks)!=set(plan):return False
    if review.get("result")!="PASS" or review.get("plan_hash")!=expected_hash:return False
    for k in plan:
        row=tasks[k]
        if row.get("status")!="Succeeded" or row.get("executor")==review.get("reviewer") or not row.get("executor") or not review.get("reviewer"):return False
        path=row.get("artifact")
        if path not in artifacts or not artifacts[path] or hashlib.sha256(artifacts[path]).hexdigest()!=row.get("sha256"):return False
    return True
