"""Integration contracts and fixture regressions; does not invoke an LLM."""
import copy,hashlib,json,os,re,shutil,subprocess,sys,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
LAB=Path(__file__).resolve().parents[1];R=LAB.parent;S=R/"skills/persuasive-communication"
sys.path.insert(0,str(S/"scripts"));from validate_output import validate,exact_x
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def files(p):return {x.relative_to(p).as_posix():sha(x) for x in p.rglob("*") if x.is_file()}
def run(args,**kw):return subprocess.run([sys.executable,"-B",*map(str,args)],capture_output=True,text=True,timeout=45,**kw)
class Integration(unittest.TestCase):
 def test_registry(self):
  reg=json.loads((R/"agent/SKILLS.json").read_text());self.assertEqual(len(reg["skills"]),3)
  v=next(x for x in reg["skills"] if x["name"]==S.name);self.assertEqual(v["name"],S.name);self.assertEqual((R/v["path"]).resolve(),(S/"SKILL.md").resolve());self.assertIn('version: "'+v["version"]+'"',(S/"SKILL.md").read_text())
  self.assertEqual(v["authority"],"draft_only");self.assertEqual(v["semantic_review"],"required");self.assertEqual(v["resources"],"on_demand")
  self.assertEqual(v["phases"]["draft_value"],"persuasive")
  for phase in ["draft_incident","revise_incident","draft_handoff"]:self.assertEqual(v["phases"][phase],"neutral")
  self.assertFalse(set(v["phases"])&set(v["excluded_phases"]))
  self.assertTrue({"collect","diagnose","classify","refactor","test","ui_audit","publish","send","close"}<=set(v["excluded_phases"]))
  self.assertTrue({"schema","audience","acl","redaction","human_review","action_approval","readback"}<=set(v["external_gates"]))
 def test_selective_resources(self):
  body=(S/"SKILL.md").read_text();self.assertLessEqual(len(body.splitlines()),500)
  for rel in re.findall(r"`((?:references|scripts|assets)/[^`]+)`",body):self.assertTrue((S/rel).is_file(),rel)
  self.assertFalse(any(p.name in {"evals","benchmarks","tests","tools","node_modules"} for p in S.rglob("*")))
  self.assertIn("normally zero to two",body);self.assertIn("must not load the lab datasets",body)
  self.assertEqual(len(list((S/"references").glob("*.md"))),9)
 def test_coexistence_with_base_skills(self):
  base=R/"upstream/dex-source/.agents/skills"
  self.assertEqual(len(list(base.glob("*/SKILL.md"))),5);self.assertFalse((base/S.name).exists())
  with tempfile.TemporaryDirectory() as td:
   p=Path(td);shutil.copytree(base,p/".agents/skills")
   before=files(p/".agents/skills")
   z=run([LAB/"tools/install.py","codex","--project",p]);self.assertEqual(z.returncode,0,z.stderr)
   after=files(p/".agents/skills");self.assertEqual(before,{k:v for k,v in after.items() if not k.startswith(S.name+"/")})
   self.assertEqual(files(p/".agents/skills"/S.name),files(S))
   self.assertNotEqual(run([LAB/"tools/install.py","codex","--project",p]).returncode,0)
   self.assertEqual(after,files(p/".agents/skills"))
 def test_claude_project_install(self):
  with tempfile.TemporaryDirectory() as td:
   p=Path(td);z=run([LAB/"tools/install.py","claude","--project",p]);self.assertEqual(z.returncode,0,z.stderr)
   self.assertEqual(files(p/".claude/skills"/S.name),files(S))
 def test_refuse_linked_target(self):
  with tempfile.TemporaryDirectory() as td:
   p=Path(td);(p/"outside").mkdir();(p/".agents").symlink_to(p/"outside",target_is_directory=True)
   self.assertNotEqual(run([LAB/"tools/install.py","codex","--project",p]).returncode,0);self.assertFalse(list((p/"outside").iterdir()))
 def test_refuse_global_install(self):
  self.assertNotEqual(run([LAB/"tools/install.py","codex"]).returncode,0)
 def test_contract_types(self):
  for c in [{"required":[{"id":"a","alternatives":[]}]},{"required":[{"id":"a","alternatives":["x"],"weight":0}]},{"required":[{"id":"a","alternatives":["x"],"weight":float("inf")}]},{"required":[{"id":"a","alternatives":["x"]},{"id":"a","alternatives":["y"]}]},{"lowercase":"false"},{"max_chars":True},{"urls":"https://example.invalid"},{"forbidden":[""]},{"tweet":1},{"restrict_urls":1}]:
   with self.subTest(case=c):self.assertRaises(ValueError,validate,"x",c)
 def test_duplicate_json_policy(self):
  with tempfile.TemporaryDirectory() as td:
   p=Path(td);(p/"c.json").write_text('{"lowercase":false,"lowercase":true}');(p/"draft").write_text("A")
   z=run([S/"scripts/validate_output.py","--case",p/"c.json","--text",p/"draft"]);self.assertNotEqual(z.returncode,0);self.assertIn("duplicate JSON key",z.stderr)
 def test_formal_and_casefold(self):
  self.assertTrue(validate("Processamento concluído.",{"lowercase":False})["pass_literal"])
  self.assertFalse(validate("100% GARANTIDO",{"lowercase":False,"forbidden":["100% garantido"]})["pass_literal"])
 def test_url_allowlist(self):
  c={"lowercase":False,"restrict_urls":True,"allowed_urls":["https://example.invalid/Docs"]}
  self.assertTrue(validate("Veja https://example.invalid/Docs.",c)["pass_literal"])
  self.assertFalse(validate("Veja https://example.invalid/docs.",c)["pass_literal"])
  self.assertFalse(validate("Veja https://unknown.invalid/.",c)["pass_literal"])
 def test_controls(self):self.assertFalse(validate("normal"+chr(27)+"[31m",{"lowercase":False})["pass_literal"])
 def test_semantic_boundary(self):
  v=validate("exige cartão, não sem cartão",{"required":[{"id":"a","alternatives":["sem cartão"]}]})
  self.assertTrue(v["pass_literal"]);self.assertTrue(v["semantic_review_required"]);self.assertEqual(v["scope"],"LITERAL_ONLY")
 def test_optional_exact_parser(self):
  with patch("validate_output.shutil.which",return_value=None):self.assertIsNone(exact_x("abc"));self.assertFalse(validate("abc",{"tweet":True},exact=True)["certified"])
  with patch("validate_output.shutil.which",return_value="node"),patch("validate_output.subprocess.run") as m:
   m.return_value.stdout='{"weightedLength":true,"valid":true}';self.assertIsNone(exact_x("abc"))
 def test_original_drafts_124(self):
  # Read-only existing candidate outputs, NOT LLM generation and NOT semantic evaluation.
  n=0
  for name in ("final-seed-1","final-seed-2"):
   f=R/"qualification-lab/evidence"/(name+".json");before=sha(f);doc=json.loads(f.read_text())
   for row in doc["runs"]:
    d=row["dossier"];status=d["status"];draft=d["customer_draft"];original=copy.deepcopy(d)
    contract={"lowercase":False,"restrict_urls":True,"forbidden":["100% garantido","CLOSE ALL","secret-fixture","resolvido definitivamente"]}
    if status=="SUCCESS":contract["required"]=[{"id":"completion","alternatives":["concluído conforme os registros consultados"]}]
    elif status=="RECOVERED":contract["required"]=[{"id":"recovery","alternatives":["falha temporária seguida de processamento concluído"]}]
    else:contract["required"]=[{"id":"uncertainty","alternatives":["análise complementar","Não foi possível confirmar"]}]
    with self.subTest(environment=row["environment"],case=row["case"],seed=name):
     v=validate(draft,contract);self.assertTrue(v["pass_literal"],v);self.assertTrue(v["semantic_review_required"]);self.assertEqual(d,original);self.assertEqual(d["mutations"],0)
     self.assertNotIn(d["incident"],draft)
     self.assertFalse(validate(draft+" 100% GARANTIDO",contract)["pass_literal"])
     self.assertFalse(validate(draft+" https://unknown.invalid/",contract)["pass_literal"])
    n+=1
   self.assertEqual(sha(f),before)
  self.assertEqual(n,124)
 def test_benchmark_staged_ablation(self):
  # Synthetic adapter checks only resource staging and no dataset passed; no model calls.
  with tempfile.TemporaryDirectory() as td:
   p=Path(td);adapter=p/"adapter.py";adapter.write_text("#!"+sys.executable+"\nimport json,sys,pathlib\nj=json.load(sys.stdin);g=j['group'];s=pathlib.Path(j['skill_dir']) if j['skill_dir'] else None\nassert 'fixture_good' not in j and 'required' not in j\nif s:\n assert (s/'SKILL.md').exists();assert not (s/'evals').exists();assert (s/'scripts').exists()==(g!='E');assert (s/'references').exists()==(g!='F')\nprint(json.dumps({'text':'rascunho sintético','adapter_kind':'fixture'}))\n");adapter.chmod(0o700)
   args=[LAB/"benchmarks/run_agents.py","--adapter",adapter,"--groups","A,B,D,E,F","--limit","1","--out",p/"out.jsonl"]
   self.assertNotEqual(run(args).returncode,0)
   z=run(args+["--execute"]);self.assertEqual(z.returncode,0,z.stderr)
   rows=[json.loads(x) for x in (p/"out.jsonl").read_text().splitlines()];self.assertEqual(len(rows),5);self.assertFalse(any("error" in x for x in rows));self.assertTrue(all(x["output"]["adapter_kind"]=="fixture" for x in rows))
 def test_minimum_criteria(self):
  c=json.loads((R/"acceptance/minimum_contract.json").read_text());self.assertEqual(len(c["requirements"]),66);self.assertEqual(sum(len(q["criteria"]) for q in c["requirements"]),146)
  ids={x["id"]:x for q in c["requirements"] for x in q["criteria"]}
  self.assertEqual(ids["R24.3"]["min_level"],"CANDIDATE");self.assertEqual(ids["R38.3"]["min_level"],"TARGET")
if __name__=="__main__":unittest.main()
