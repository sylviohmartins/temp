"""Literal contract checks; not a semantic/factual judge. Python 3.10+."""
import argparse,json,re,unicodedata,subprocess,shutil,math
from pathlib import Path
URL=re.compile(r'https?://[^\s<>"`]+',re.I)
WORD=re.compile(r'\b[^\W\d_]+(?:[\w-]*[^\W\d_])?\b',re.UNICODE)
def urls(text):
    return [m.group().rstrip('.,;:!?)]}') for m in URL.finditer(text)]
def contains(text, term):
    return bool(re.search(r'(?<!\w)'+re.escape(term)+r'(?!\w)',text))
def estimate_x(text):
    # conservative codepoint estimate; NOT exact for emoji clusters, URL extraction, NFC edge cases
    text=unicodedata.normalize('NFC',text)
    for u in urls(text): text=text.replace(u,'x'*23,1)
    return sum(1 if n<=4351 or 8192<=n<=8205 or 8208<=n<=8223 or 8242<=n<=8247 else 2 for n in map(ord,text))
def exact_x(text):
    if not shutil.which('node'): return None
    try:
        p=subprocess.run(['node',str(Path(__file__).with_name('x_count.cjs'))],input=text,text=True,capture_output=True,timeout=10,check=True)
        value=json.loads(p.stdout)
        if not isinstance(value,dict) or type(value.get('weightedLength')) is not int or value['weightedLength']<0 or type(value.get('valid')) is not bool: return None
        return value
    except (OSError,subprocess.SubprocessError,ValueError): return None
def validate_contract(case):
    if not isinstance(case,dict): raise ValueError("contract must be an object")
    for k in ("urls","forbidden","allowed_case","allowed_urls"):
        value=case.get(k,[])
        if not isinstance(value,list) or any(not isinstance(x,str) or not x.strip() for x in value): raise ValueError("invalid "+k)
    for k in ("lowercase","tweet","restrict_urls"):
        if k in case and type(case[k]) is not bool: raise ValueError("invalid "+k)
    if "max_chars" in case and (type(case["max_chars"]) is not int or case["max_chars"]<1): raise ValueError("invalid max_chars")
    units=case.get("required",[])
    if not isinstance(units,list): raise ValueError("invalid required")
    seen=set()
    for u in units:
        if not isinstance(u,dict) or not isinstance(u.get("id"),str) or not u["id"].strip() or u["id"] in seen: raise ValueError("invalid or duplicate requirement")
        seen.add(u["id"]); a=u.get("alternatives")
        if not isinstance(a,list) or not a or any(not isinstance(t,str) or not t.strip() for t in a): raise ValueError("invalid alternatives")
        w=u.get("weight",1)
        if type(w) not in (int,float) or not math.isfinite(w) or w<=0: raise ValueError("invalid weight")
        if "critical" in u and type(u["critical"]) is not bool: raise ValueError("invalid critical")
def validate(text,case,exact=False):
    if not isinstance(text,str): raise ValueError("text must be a string")
    validate_contract(case)
    errors=[]; warnings=[]; units=case.get('required',[]); matched=[]
    if not text.strip(): errors.append('empty')
    if any(ord(c)<32 and c not in '\n\r\t' or 127<=ord(c)<160 for c in text): errors.append('control_character')
    for u in units:
        ok=any(contains(text,t) for t in u['alternatives'])
        matched.append(ok)
        if not ok and u.get('critical',True): errors.append('missing:'+u['id'])
    for term in case.get('forbidden',[]):
        if contains(text.casefold(),term.casefold()): errors.append('forbidden:'+term)
    for url in case.get('urls',[]):
        if url not in urls(text): errors.append('url:'+url)
    if case.get('restrict_urls',False):
        approved=set(case.get('urls',[]))|set(case.get('allowed_urls',[]))
        if any(u not in approved for u in urls(text)): errors.append('unapproved_url')
    allowed=set(case.get('allowed_case',[]))
    if case.get('lowercase',True):
        clean=URL.sub('',text); clean=re.sub(r'`[^`]*`','',clean)
        for word in WORD.findall(clean):
            if any(c.isupper() for c in word) and word not in allowed and not (word.isupper() and len(word)>1):
                errors.append('case:'+word)
    limit=case.get('max_chars')
    if limit is not None and len(text)>limit: errors.append('max_chars')
    x=None
    if case.get('tweet'):
        x=exact_x(text) if exact else None
        if x is None:
            x={'weightedLength':estimate_x(text),'exact':False}; warnings.append('tweet count provisional; exact parser unavailable or disabled')
            if x['weightedLength']>280: warnings.append('provisional count exceeds 280; verify or shorten')
        else:
            x['exact']=True
            if not x['valid'] or x['weightedLength']>280: errors.append('tweet_invalid')
    total=sum(u.get('weight',1) for u in units); retained=sum(u.get('weight',1) for u,m in zip(units,matched) if m)
    return {'pass_literal':not errors,'certified':not errors and not warnings,'scope':'LITERAL_ONLY','semantic_review_required':True,'errors':sorted(set(errors)),'warnings':warnings,'characters':len(text),'tweet':x,'retention_literal':retained/total if total else None,'density_per_100_chars':100*retained/max(1,len(text)) if total else None}
def unique_object(pairs):
    result={}
    for k,v in pairs:
        if k in result: raise ValueError("duplicate JSON key")
        result[k]=v
    return result
def main():
    p=argparse.ArgumentParser();p.add_argument('--case',type=Path,required=True);p.add_argument('--text',type=Path,required=True);p.add_argument('--exact-x',action='store_true');a=p.parse_args()
    try: result=validate(a.text.read_text(encoding='utf-8'),json.loads(a.case.read_text(encoding='utf-8'),object_pairs_hook=unique_object),a.exact_x)
    except (OSError,ValueError,KeyError,TypeError) as e: p.error(str(e))
    print(json.dumps(result,ensure_ascii=False,indent=2));return 1 if not result['pass_literal'] else 2 if result['warnings'] else 0
if __name__=='__main__': raise SystemExit(main())
