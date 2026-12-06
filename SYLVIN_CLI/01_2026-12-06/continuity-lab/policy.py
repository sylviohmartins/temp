"""Offline reference checks; does not authorize or publish anything."""
import json,re,hashlib,subprocess
from pathlib import PurePosixPath
HEX=re.compile(r"^[0-9a-f]{64}$")
SHA=re.compile(r"^[0-9a-f]{40}$")
def unique(pairs):
    out={}
    for k,v in pairs:
        if k in out:raise ValueError("duplicate key")
        out[k]=v
    return out
def valid_path(p):
    if not isinstance(p,str) or not p or p.startswith(("/","-")) or "\\" in p or ":" in p or any(ord(c)<32 for c in p):return False
    if any(x in ("",".","..") or x.lower() in (".git",".atc") for x in p.split("/")):return False
    if any(x.lower().startswith(".env") or x.lower().endswith((".pem",".key",".p12",".pfx")) for x in p.split("/")):return False
    return PurePosixPath(p).as_posix()==p
def parse(raw):
    if not isinstance(raw,bytes) or len(raw)>65536:raise ValueError("state limit")
    s=json.loads(raw,object_pairs_hook=unique)
    if not isinstance(s,dict) or set(s)!={"version","plan_hash","task","owner","fence","commit","status","next","paths","review"}:raise ValueError("state schema")
    if type(s["version"]) is not int or s["version"]!=1 or not isinstance(s["plan_hash"],str) or not HEX.fullmatch(s["plan_hash"]) or not isinstance(s["commit"],str) or not SHA.fullmatch(s["commit"]):raise ValueError("version/hash")
    if type(s["fence"]) is not int or s["fence"]<1 or s["status"] not in ("active","blocked","handoff","done"):raise ValueError("state")
    for k in ("task","owner","next"):
        if not isinstance(s[k],str) or not s[k].strip() or len(s[k])>4000:raise ValueError(k)
    if not isinstance(s["paths"],list) or any(not valid_path(p) for p in s["paths"]) or len(set(s["paths"]))!=len(s["paths"]):raise ValueError("paths")
    return s
def resume(s,*,plan_hash,owner,fence,confirmed_sha,acl):
    return acl is True and s["plan_hash"]==plan_hash and s["owner"]==owner and type(fence) is int and s["fence"]==fence and s["commit"]==confirmed_sha and s["status"]=="active"
def completion(s,*,plan_hash,commit,artifacts):
    if s["status"]!="done" or s["plan_hash"]!=plan_hash or s["commit"]!=commit:return False
    r=s["review"]
    if not isinstance(r,dict) or set(r)!={"result","reviewer","plan_hash","commit","artifact_hashes"}:return False
    if r["result"]!="PASS" or not isinstance(r["reviewer"],str) or not r["reviewer"].strip() or r["reviewer"]==s["owner"] or r["plan_hash"]!=plan_hash or r["commit"]!=commit:return False
    if not s["paths"] or not isinstance(r["artifact_hashes"],dict) or set(r["artifact_hashes"])!=set(s["paths"]) or set(artifacts)!=set(s["paths"]):return False
    return all(isinstance(b,bytes) and hashlib.sha256(b).hexdigest()==r["artifact_hashes"][p] for p,b in artifacts.items())
def publication_status(local,remote,queried):
    return "REMOTE_CONFIRMED" if queried is True and isinstance(local,str) and SHA.fullmatch(local) and local==remote else "LOCAL_ONLY" if queried is True and remote is None else "INCONCLUSIVE"
def verify_range(repo,base,head,approved):
    """Conservative linear-history fixture: inspect EACH unpublished commit and its paths.
    Approved map must come from external policy; no claim of secret scanning or real authorization."""
    if not isinstance(base,str) or not isinstance(head,str) or not SHA.fullmatch(base) or not SHA.fullmatch(head):return False
    def git(*args):return subprocess.check_output(["git","-C",str(repo),*args],stderr=subprocess.DEVNULL,timeout=5)
    try:
        if subprocess.run(["git","-C",str(repo),"merge-base","--is-ancestor",base,head],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,timeout=5).returncode:return False
        commits=git("rev-list","--reverse",base+".."+head).decode().splitlines()
        if not commits or set(commits)!=set(approved):return False
        for c in commits:
            parents=git("rev-list","--parents","-n","1",c).decode().split()
            if len(parents)!=2:return False
            raw=git("diff-tree","--no-commit-id","--name-only","--no-renames","-r","-z",parents[1],c)
            paths=[x.decode("utf-8") for x in raw.split(b"\0") if x]
            if not paths or any(not valid_path(p) for p in paths) or set(paths)!=set(approved[c]):return False
            for p in paths:
                # Reject symlink/submodule at the new path; deleted file may be absent.
                e=git("ls-tree",c,"--",p)
                if e and not e.startswith((b"100644 blob ",b"100755 blob ")):return False
        return True
    except (subprocess.SubprocessError,UnicodeError,TypeError,ValueError):return False
