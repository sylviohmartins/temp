import unittest,tempfile,json,sys
from pathlib import Path
from stage import build,ROOT
from preflight import ready
class Native(unittest.TestCase):
 def setUp(self):self.t=tempfile.TemporaryDirectory();self.base=Path(self.t.name)
 def tearDown(self):self.t.cleanup()
 def test_project(self):
  p=self.base/"stage";out=build(p);self.assertEqual((out["profiles"],out["skills"],out["installed"],out["invoked"]),(8,4,False,False))
  self.assertEqual(len(list((p/".devin/agents").glob("*.md"))),8);self.assertFalse((p/".devin-plugin").exists())
 def test_plugin(self):
  p=self.base/"stage";out=build(p,"plugin");self.assertEqual(json.loads((p/".devin-plugin/plugin.json").read_text())["name"],"sylvin");self.assertFalse((p/".devin").exists())
  self.assertFalse((p/"hooks.json").exists());self.assertFalse((p/".mcp.json").exists());self.assertFalse((p/"AGENTS.md").exists())
 def test_canonical_bytes(self):
  p=self.base/"stage";build(p,"plugin")
  for s in json.loads((ROOT/"agent/SKILLS.json").read_text())["skills"]:
   src=(ROOT/s["path"]).parent
   for f in src.rglob("*"):
    if f.is_file():self.assertEqual(f.read_bytes(),(p/"skills"/s["name"]/f.relative_to(src)).read_bytes())
 def test_profile_tools(self):
  p=self.base/"stage";build(p,"plugin")
  for f in (p/"agents").glob("*.md"):
   s=f.read_text();self.assertNotIn("max-nesting:",s);self.assertNotIn("model:",s);self.assertNotIn("run_subagent",s)
   if f.stem not in ("sylvin-implementer","sylvin-test-runner"):self.assertNotIn("  - exec",s);self.assertNotIn("  - edit",s)
   self.assertTrue(s.startswith("---\nname: "))
 def test_no_overwrite(self):
  p=self.base/"stage";p.mkdir();(p/"sentinel").write_text("keep")
  with self.assertRaises(FileExistsError):build(p)
  self.assertEqual((p/"sentinel").read_text(),"keep")
 def test_no_linked_destination(self):
  p=self.base/"real";p.mkdir();(self.base/"link").symlink_to(p,target_is_directory=True)
  with self.assertRaises(ValueError):build(self.base/"link"/"stage")
  self.assertFalse((p/"stage").exists())
 def test_no_inside(self):
  with self.assertRaises(ValueError):build(ROOT/"stage-test")
 def test_invalid_mode(self):
  with self.assertRaises(ValueError):build(self.base/"stage","both")
 def test_preflight(self):
  args=dict(kind="inference",authorized=True,policy_match=True,budget_reserved=True,hard_cap_required=True,hard_cap_available=True,runtime_verified=True,sandbox_verified=True)
  self.assertEqual(ready(**args),"READY_FOR_EXISTING_GATE")
  for k in ("authorized","policy_match","budget_reserved","hard_cap_available","runtime_verified"):
   self.assertEqual(ready(**dict(args,**{k:False})),"BLOCKED")
  self.assertEqual(ready(**dict(args,authorized="true")),"BLOCKED")
  self.assertEqual(ready(**dict(args,kind="exec",sandbox_verified=False)),"BLOCKED")
 def test_read_only_profile_count(self):
  roles=json.loads((ROOT/"agent/PROFILES.json").read_text())["profiles"];self.assertEqual(sum(r["execution"]=="read_only_profile" for r in roles),6)
if __name__=="__main__":unittest.main()
