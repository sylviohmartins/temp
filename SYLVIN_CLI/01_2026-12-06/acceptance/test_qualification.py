import unittest,tempfile,json,hashlib,copy
from pathlib import Path
from check_qualification import check,digest
class Gate(unittest.TestCase):
 def setUp(self):
  self.tmp=tempfile.TemporaryDirectory();self.root=Path(self.tmp.name);self.contract=Path(__file__).with_name("minimum_contract.json")
  c=json.loads(self.contract.read_text());self.p={"id":"synthetic-shape-plan","contract_sha256":digest(self.contract),"target_fingerprint":"fake-target","requirements":copy.deepcopy(c["requirements"])}
  self.e=self.root/"evidence";self.e.mkdir();(self.e/"log.txt").write_text("synthetic gate fixture only")
  artifact={"path":"log.txt","locator":"fixture line 1","sha256":digest(self.e/"log.txt"),"bytes":(self.e/"log.txt").stat().st_size}
  def row(id):
   return {"id":id,"decision":"ADAPT","state":"VALIDATED","analysis":"fixture analysis","reason":"fixture reason","evidence":"fixture evidence","alternative":"fixture alternative","impact":"fixture impact","expected":"fixture expected","observed":"fixture observed","version":"v1"}
  self.r={"plan_id":self.p["id"],"target_fingerprint":"fake-target","version":"v1","security_regression":"PASS","mode":"TARGET","requirements":[]}
  for req in self.p["requirements"]:
   rr=row(req["id"]);rr["criteria"]=[]
   for c in req["criteria"]:
    b=row(c["id"]);b["tests"]=[{"kind":kind,"level":c["min_level"],"result":"PASS","version":"v1","expected":"fixture expected","observed":"fixture observed","command":"fixture command","environment":"fixture environment","artifacts":[copy.deepcopy(artifact)]} for kind in ("POSITIVE","NEGATIVE")]
    rr["criteria"].append(b)
   self.r["requirements"].append(rr)
 def tearDown(self):self.tmp.cleanup()
 def run_gate(self,rehash=True):
  p=self.root/"plan.json";p.write_text(json.dumps(self.p))
  if rehash:self.r["plan_sha256"]=digest(p)
  rp=self.root/"report.json";rp.write_text(json.dumps(self.r))
  return check(self.contract,p,rp,self.e)
 def first(self):return self.r["requirements"][0]["criteria"][0]
 def fail(self):self.assertFalse(self.run_gate()["complete"])
 def test_shape_only(self):self.assertTrue(self.run_gate()["complete"])
 def test_minimum_omitted_both(self):self.p["requirements"][0]["criteria"].pop();self.r["requirements"][0]["criteria"].pop();self.fail()
 def test_minimum_downgrade(self):self.p["requirements"][0]["criteria"][0]["min_level"]="REVIEW";self.fail()
 def test_minimum_description_changed(self):self.p["requirements"][0]["criteria"][0]["description"]="different";self.fail()
 def test_mandatory_changed(self):self.p["requirements"][0]["criteria"][0]["mandatory"]=False;self.fail()
 def test_synthetic_for_target(self):self.r["mode"]="SYNTHETIC";self.fail()
 def test_test_level(self):self.first()["tests"][0]["level"]="SYNTHETIC";self.fail()
 def test_missing_negative(self):self.first()["tests"].pop();self.fail()
 def test_stale(self):self.first()["tests"][0]["version"]="old";self.fail()
 def test_failed_test(self):self.first()["tests"][0]["result"]="FAIL";self.fail()
 def test_fake_path(self):self.first()["tests"][0]["artifacts"][0]["path"]="missing";self.fail()
 def test_hash_mutation(self):(self.e/"log.txt").write_text("changed");self.fail()
 def test_path_escape(self):self.first()["tests"][0]["artifacts"][0]["path"]="../plan.json";self.fail()
 def test_symlink(self):(self.e/"link").symlink_to(self.e/"log.txt");self.first()["tests"][0]["artifacts"][0]["path"]="link";self.fail()
 def test_missing_artifact(self):self.first()["tests"][0]["artifacts"]=[];self.fail()
 def test_unbound_plan(self):self.r["plan_sha256"]="wrong";self.assertFalse(self.run_gate(False)["complete"])
 def test_wrong_contract(self):self.p["contract_sha256"]="wrong";self.fail()
 def test_wrong_target(self):self.r["target_fingerprint"]="other";self.fail()
 def test_honest_block(self):
  self.r["requirements"][0].update(decision="BLOCKED",state="BLOCKED",next_action="approved target needed")
  x=self.run_gate();self.assertFalse(x["complete"]);self.assertFalse(x["errors"])
if __name__=="__main__":unittest.main()
