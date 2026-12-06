"""Illustrative offline validation of profile manifests; not the future CLI."""
from pathlib import Path
import copy,json,yaml
from jsonschema import Draft202012Validator
root=Path(__file__).resolve().parent
schema=json.loads((root/'profile.schema.json').read_text());Draft202012Validator.check_schema(schema)
validator=Draft202012Validator(schema); results=[]
def verify(name,fn,expect=True):
    try: fn();actual=True
    except (ValueError,AssertionError,FileNotFoundError):actual=False
    assert actual==expect,name
    results.append({'name':name,'passed':True})
def validate(path,config,docs_override=None):
    if not validator.is_valid(config):raise ValueError('schema')
    docs={}
    for typ,ref in config['documents'].items():
        f=(path/ref).resolve()
        if f.parent!=path.resolve():raise ValueError('path')
        obj=(docs_override or {}).get(typ) or yaml.safe_load(f.read_text())
        if obj['project_id']!=config['project_id'] or obj['type']!=typ or obj['schema_version']!='1.0':raise ValueError('scope')
        docs[typ]=obj['content']
    if docs['policy']!={'external_network':False,'mutations':False,'allowed_mode':'PLAN'}:raise ValueError('fixture policy')
    nodes=set(docs['architecture']['nodes'])
    if set(docs['ownership']['nodes'])!=nodes or docs['rules']['terminal_success_event'] not in nodes:raise ValueError('inconsistent graph')
    if any(not set(edge)<=nodes for edge in docs['architecture']['edges']):raise ValueError('unknown node')
    return {'project_id':config['project_id'],'mode':config['mode'],'correlation_key':docs['identifiers']['correlation_key'],'terminal_event':docs['rules']['terminal_success_event']}
resolved=[]
for domain in ('cnab','orders'):
    d=root/'profiles'/domain; c=yaml.safe_load((d/'profile.yaml').read_text());verify(domain+' valid',lambda:validate(d,c));resolved.append(validate(d,c))
    for label,mut in [('unknown key',lambda x:x.update(secret='forbidden')),('mutation',lambda x:x.update(mode='APPLY')),('missing doc',lambda x:x['documents'].pop('rules')),('path traversal',lambda x:x['documents'].update(rules='../rules.yaml')),('cross-profile',lambda x:x.update(project_id='another')),('unknown environment',lambda x:x.update(environment='prd'))]:
        m=copy.deepcopy(c);mut(m);verify(domain+' '+label,lambda:validate(d,m),False)
    policy=yaml.safe_load((d/'policy.yaml').read_text());policy['content']['mutations']=True;verify(domain+' policy escalation',lambda:validate(d,c,{'policy':policy}),False)
assert resolved[0]['correlation_key']!=resolved[1]['correlation_key']
assert resolved[0]['terminal_event']!=resolved[1]['terminal_event']
(root/'profile_results.json').write_text(json.dumps({'scope':'synthetic schema/reference/policy test only; no real CLI','resolved':resolved,'tests':results,'passed':len(results)},indent=2))
print(len(results),'profile checks passed')
