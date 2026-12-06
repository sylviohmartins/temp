import re,json
from pathlib import Path
import yaml
R=Path(__file__).resolve().parents[1]; S=R.parent/'skills/persuasive-communication'
def check(s=S):
    t=(s/'SKILL.md').read_text(); m=re.fullmatch(r'---\n(.*?)\n---\n(.*)',t,re.S); assert m,'frontmatter'; d=yaml.safe_load(m[1]); n=d['name']; assert re.fullmatch('[a-z0-9]+(?:-[a-z0-9]+)*',n) and len(n)<=64 and n==s.name; assert isinstance(d['description'],str) and 0<len(d['description'])<=1024; assert len(t.splitlines())<=500; assert all(isinstance(k,str) and isinstance(v,str) for k,v in d.get('metadata',{}).items()); refs=re.findall(r'`((?:references|scripts)/[^`]+)`',m[2]); assert all((s/r).is_file() for r in refs); assert (s/'LICENSE').is_file(); assert len(d.get('compatibility',''))<=500; assert not any(x.is_symlink() for x in s.rglob('*')); a=yaml.safe_load((s/'agents/openai.yaml').read_text()); assert 25<=len(a['interface']['short_description'])<=64; assert '$'+n in a['interface']['default_prompt']; return {'name':n,'description_chars':len(d['description']),'skill_lines':len(t.splitlines()),'skill_bytes':len(t.encode()),'linked_files':len(refs),'pass':True}
if __name__=='__main__': print(json.dumps(check(),indent=2))
