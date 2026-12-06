"""Opt-in model benchmark via user-supplied adapter executable. No calls by default.
Adapter receives JSON on stdin: group, prompt, skill_dir, case_id; emits JSON
with text and optional usage, references_read and activated. Must isolate sessions.
"""
import argparse,json,random,subprocess,time,sys,hashlib,tempfile,shutil
from pathlib import Path
R=Path(__file__).resolve().parents[1];S=R.parent/'skills/persuasive-communication';sys.path.insert(0,str(S/'scripts'))
from validate_output import validate
p=argparse.ArgumentParser();p.add_argument('--adapter',type=Path,required=True);p.add_argument('--split',choices=['dev','validation','test'],default='test');p.add_argument('--groups',default='A,B,C,D,E,F');p.add_argument('--limit',type=int,default=6);p.add_argument('--repeats',type=int,default=1);p.add_argument('--out',type=Path,required=True);p.add_argument('--third-party-skill',type=Path);p.add_argument('--seed',type=int,default=42);p.add_argument('--timeout',type=int,default=180);p.add_argument('--execute',action='store_true');a=p.parse_args()
if not a.execute: p.error('explicit --execute required; model usage may cost money')
groups=a.groups.split(',')
if not groups or len(set(groups))!=len(groups) or not set(groups)<=set('ABCDEF') or a.limit<=0 or a.repeats<=0 or a.timeout<=0:p.error('invalid benchmark parameters')
if 'C' in groups and not a.third_party_skill:p.error('group C requires inspected third-party skill path')
cases=[json.loads(l) for l in (R/f'evals/datasets/{a.split}.jsonl').read_text().splitlines()];rng=random.Random(a.seed);rng.shuffle(cases);jobs=[(c,g,k) for c in cases[:a.limit] for g in groups for k in range(a.repeats)];rng.shuffle(jobs);a.out.parent.mkdir(parents=True,exist_ok=True)
with a.out.open('x',encoding='utf-8') as f:
 for c,g,k in jobs:
  prompt=c['input'];
  if g=='B':prompt+=' Preserve fatos, condições, números e links; use linguagem direta, benefício concreto, ação proporcional e revise antes de responder.'
  job={'group':g,'case_id':c['id'],'prompt':prompt,'skill_dir':str(a.third_party_skill.resolve()) if g=='C' else str(S) if g in 'DEF' else None,'allow_scripts':g!='E','allow_references':g!='F','repeat':k,'seed':a.seed};start=time.perf_counter();row={'id':c['id'],'group':g,'repeat':k,'prompt_sha256':hashlib.sha256(prompt.encode()).hexdigest()}
  try:
   with tempfile.TemporaryDirectory(prefix='communication-trial-') as td:
    work=Path(td)
    if g in 'CDEF':
     source=Path(job['skill_dir']); staged=work/source.name
     ignore=shutil.ignore_patterns('__pycache__','node_modules',*(['scripts'] if g=='E' else ['references','assets'] if g=='F' else []))
     shutil.copytree(source,staged,ignore=ignore)
     job['skill_dir']=str(staged)
    proc=subprocess.run([str(a.adapter.resolve())],input=json.dumps(job,ensure_ascii=False),text=True,capture_output=True,timeout=a.timeout,check=True,cwd=work)
    o=json.loads(proc.stdout);row.update(output=o,checks=validate(o['text'],c,exact=True),isolation='staged resources; adapter sandbox and actual activation unverified')
  except (OSError,ValueError,KeyError,TypeError,subprocess.SubprocessError) as e:row['error']=type(e).__name__
  row['elapsed_s']=time.perf_counter()-start;f.write(json.dumps(row,ensure_ascii=False)+'\n');f.flush()
print(f'{len(jobs)} jobs recorded in {a.out}')
