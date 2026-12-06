"""Compare authored fixtures, and test detection of known literal violations. No model calls."""
import json,sys,time,statistics
from pathlib import Path
R=Path(__file__).resolve().parents[1];sys.path.insert(0,str(R.parent/'skills/persuasive-communication/scripts'))
from validate_output import validate
cases=[json.loads(l) for l in (R/'evals/datasets/cases.jsonl').read_text().splitlines()];rows=[]
for c in cases:
 for group,text in [('generic_fixture',c['fixture_bad']),('authored_fixture',c['fixture_good']),('omission_mutation',c['fixture_good'].replace(next(t for t in c['required'][0]['alternatives'] if t in c['fixture_good']),'[omitido]',1)),('fabricated_claim_mutation',c['fixture_good']+' 100% garantido')]:
  t=time.perf_counter_ns();res=validate(text,c);rows.append(dict(id=c['id'],split=c['split'],domain=c['domain'],group=group,text=text,elapsed_us=(time.perf_counter_ns()-t)/1000,**res))
summary={}
for group in {r['group'] for r in rows}:
 g=[r for r in rows if r['group']==group];summary[group]={'n':len(g),'literal_pass':sum(r['pass_literal'] for r in g),'certified_literal':sum(r['certified'] for r in g),'mean_literal_retention':statistics.mean(r['retention_literal'] for r in g),'mean_chars':statistics.mean(r['characters'] for r in g),'mean_density':statistics.mean(r['density_per_100_chars'] for r in g),'median_validator_us':statistics.median(r['elapsed_us'] for r in g)}
p=R/'evals/results';(p/'local-raw.jsonl').write_text(''.join(json.dumps(r,ensure_ascii=False)+'\n' for r in rows));(p/'local-summary.json').write_text(json.dumps(summary,indent=2));print(json.dumps(summary,indent=2))
