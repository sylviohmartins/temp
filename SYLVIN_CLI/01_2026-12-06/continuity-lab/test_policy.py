import unittest,json,hashlib,tempfile,subprocess,os,copy
from pathlib import Path
from policy import parse,resume,completion,publication_status,verify_range,valid_path
class State(unittest.TestCase):
 def setUp(self):
  self.s={"version":1,"plan_hash":"a"*64,"task":"t1","owner":"A","fence":1,"commit":"b"*40,"status":"active","next":"test","paths":["app.py"],"review":None}
 def parse(self):return parse(json.dumps(self.s).encode())
 def test_valid(self):self.assertEqual(self.parse(),self.s)
 def test_duplicate(self):
  with self.assertRaises(ValueError):parse(json.dumps(self.s).replace('"version": 1','"version": 0, "version": 1').encode())
 def test_path(self):
  for p in ("../outside","/etc/passwd",".env","a/.git/x","a\\b","a//b","-bad"):
   self.assertFalse(valid_path(p),p)
 def test_forged_state(self):
  self.s.update(status="done",review={"exit_code":0});self.assertFalse(completion(self.parse(),plan_hash="a"*64,commit="b"*40,artifacts={"app.py":b"x"}))
 def test_stale_fencing(self):
  args=dict(plan_hash="a"*64,owner="A",fence=1,confirmed_sha="b"*40,acl=True)
  self.assertTrue(resume(self.parse(),**args))
  for k,v in [("fence",2),("owner","B"),("acl",False),("confirmed_sha","c"*40),("plan_hash","d"*64)]:
   self.assertFalse(resume(self.parse(),**dict(args,**{k:v})),k)
 def test_review_binding(self):
  data={"app.py":b"x"}
  self.s.update(status="done",review={"result":"PASS","reviewer":"B","plan_hash":"a"*64,"commit":"b"*40,"artifact_hashes":{"app.py":hashlib.sha256(b"x").hexdigest()}})
  self.assertTrue(completion(self.parse(),plan_hash="a"*64,commit="b"*40,artifacts=data))
  self.assertFalse(completion(self.parse(),plan_hash="a"*64,commit="b"*40,artifacts={"app.py":b"changed"}))
  self.s["review"]["reviewer"]="A";self.assertFalse(completion(self.parse(),plan_hash="a"*64,commit="b"*40,artifacts=data))
 def test_confirmation(self):
  self.assertEqual(publication_status("b"*40,"b"*40,True),"REMOTE_CONFIRMED")
  self.assertEqual(publication_status("b"*40,None,True),"LOCAL_ONLY")
  self.assertEqual(publication_status("b"*40,"c"*40,True),"INCONCLUSIVE")
  self.assertEqual(publication_status("b"*40,"b"*40,False),"INCONCLUSIVE")
class Git(unittest.TestCase):
 def setUp(self):
  self.t=tempfile.TemporaryDirectory();self.r=Path(self.t.name)/"a";self.r.mkdir()
  self.git("init","-b","work/demo");self.git("config","user.name","Lab");self.git("config","user.email","lab@example.invalid")
  self.base=self.commit("README.md","base")
 def tearDown(self):self.t.cleanup()
 def git(self,*a):
  return subprocess.check_output(["git","-C",str(self.r),*a],stderr=subprocess.DEVNULL,text=True).strip()
 def commit(self,p,s):
  (self.r/p).write_text(s);self.git("add","--",p);self.git("commit","-m",p);return self.git("rev-parse","HEAD")
 def test_reviewed(self):
  c=self.commit("app.py","x");self.assertTrue(verify_range(self.r,self.base,c,{c:["app.py"]}))
 def test_unreviewed_sync(self):
  a=self.commit("app.py","x");b=self.commit("unreviewed.txt","y")
  self.assertFalse(verify_range(self.r,self.base,b,{a:["app.py"]}))
 def test_hidden_history(self):
  a=self.commit("unreviewed.txt","x");self.git("rm","unreviewed.txt");self.git("commit","-m","remove");b=self.git("rev-parse","HEAD")
  self.assertFalse(verify_range(self.r,self.base,b,{a:["app.py"],b:["unreviewed.txt"]}))
 def test_wrong_paths(self):
  a=self.commit("app.py","x");self.assertFalse(verify_range(self.r,self.base,a,{a:["README.md"]}))
 def test_divergence(self):
  a=self.commit("app.py","x");self.git("switch","-c","scratch",self.base);b=self.commit("b.py","y")
  self.assertFalse(verify_range(self.r,a,b,{b:["b.py"]}))
 def test_symlink(self):
  (self.r/"link").symlink_to("README.md");self.git("add","link");self.git("commit","-m","link");c=self.git("rev-parse","HEAD")
  self.assertFalse(verify_range(self.r,self.base,c,{c:["link"]}))
 def test_git_remote_handoff(self):
  remote=Path(self.t.name)/"remote.git";self.git("init","--bare",str(remote));self.git("remote","add","origin",str(remote));a=self.commit("app.py","x")
  self.assertTrue(verify_range(self.r,self.base,a,{a:["app.py"]}));self.git("push","origin","HEAD:refs/heads/work/demo")
  confirmed=self.git("ls-remote","origin","refs/heads/work/demo").split()[0]
  self.assertEqual(publication_status(a,confirmed,True),"REMOTE_CONFIRMED")
  clone=Path(self.t.name)/"b";self.git("clone","-b","work/demo",str(remote),str(clone))
  self.assertEqual((clone/"app.py").read_text(),"x")
class Registry(unittest.TestCase):
 def test_catalog(self):
  root=Path(__file__).resolve().parents[1];d=json.loads((root/"agent/SKILLS.json").read_text())["skills"]
  self.assertEqual(len(d),4);self.assertEqual(len({x["name"] for x in d}),4)
  for x in d:
   self.assertTrue((root/x["path"]).is_file());self.assertFalse(set(x["phases"])&set(x["excluded_phases"]))
if __name__=="__main__":unittest.main()
