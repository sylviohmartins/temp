import argparse,shutil
from pathlib import Path
def main():
    p=argparse.ArgumentParser();p.add_argument("agent",choices=["codex","claude"]);p.add_argument("--project",type=Path,required=True);a=p.parse_args()
    project=a.project.resolve()
    if not project.is_dir():p.error("existing project directory required")
    src=Path(__file__).resolve().parents[2]/"skills/persuasive-communication"
    base=project/(".agents" if a.agent=="codex" else ".claude")/"skills";dest=base/src.name
    if any(x.is_symlink() for x in (base,base.parent,dest)) or dest.exists():p.error("existing or linked destination; inspect and reconcile, never overwrite")
    if any(x.is_symlink() for x in src.rglob("*")):p.error("linked source refused")
    base.mkdir(parents=True,exist_ok=True)
    shutil.copytree(src,dest,ignore=shutil.ignore_patterns("__pycache__","node_modules"))
    print(dest)
if __name__=="__main__":main()
