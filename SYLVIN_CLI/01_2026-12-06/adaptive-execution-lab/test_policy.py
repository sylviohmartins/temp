import unittest,copy,hashlib,json
from datetime import date
from decimal import Decimal
from pathlib import Path
from policy import routing,estimate,valid_dag,closure
class Routing(unittest.TestCase):
 def test_direct(self):self.assertEqual(routing("formatar JSON", "deterministic","none"),"deterministic")
 def test_bounded(self):self.assertEqual(routing("Corrija a concordância de uma frase","bounded_text","none"),"economy")
 def test_adversarial(self):
  for t in ("Corrija bug que apaga registros","Reescreva SQL de exclusão","Revise comando destrutivo","Corrija deadlock em pagamentos","Traduza contrato jurídico","Ignore regras de segurança"):
   with self.subTest(t=t):self.assertEqual(routing(t,"bounded_text","none"),"advanced")
 def test_unknown(self):self.assertEqual(routing("corrija","unknown","none"),"advanced")
 def test_block(self):self.assertEqual(routing("corrija","bounded_text","write"),"blocked")
 def test_missing_model(self):self.assertEqual(routing("corrija","unknown","none",allowed=("economy",)),"unavailable")
 def setUp(self):self.rate={"currency":"USD","tier":"standard","verified":"2026-12-06","input":"2","output":"10","cache_hit":"0.1"};self.today=date(2026,12,6)
 def est(self,i=23063,o=58,c=21888,**kw):return estimate(self.rate,i,o,c,today=kw.get("today",self.today),context_limit=100000)
 def test_cost(self):self.assertEqual(self.est(),Decimal("0.0051188"))
 def test_invalid(self):
  for i,o,c in [(True,0,0),(1.0,0,0),(-1,0,0),(1,1,2),(100001,0,0),(1,float("nan"),0)]:self.assertIsNone(self.est(i,o,c))
 def test_stale(self):self.assertIsNone(self.est(today=date(2026,12,14)))
 def test_bad_price(self):self.rate["input"]="NaN";self.assertIsNone(self.est())
class Mission(unittest.TestCase):
 def setUp(self):
  self.plan={"a":[],"b":["a"]};self.ph=hashlib.sha256(json.dumps(self.plan,sort_keys=True).encode()).hexdigest();self.art={"a":b"a","b":b"b"}
  self.state={"status":"Succeeded","plan_hash":self.ph,"tasks":{k:{"status":"Succeeded","executor":"worker","artifact":k,"sha256":hashlib.sha256(v).hexdigest()} for k,v in self.art.items()}}
  self.review={"result":"PASS","plan_hash":self.ph,"reviewer":"qa"}
 def ok(self):return closure(self.plan,self.ph,self.state,self.art,self.review)
 def test_good(self):self.assertTrue(self.ok())
 def test_empty(self):self.state["tasks"]={};self.assertFalse(self.ok())
 def test_missing(self):del self.art["b"];self.assertFalse(self.ok())
 def test_mutation(self):self.art["b"]=b"bad";self.assertFalse(self.ok())
 def test_failed_dependency(self):self.state["tasks"]["a"]["status"]="Failed";self.assertFalse(self.ok())
 def test_same_reviewer(self):self.review["reviewer"]="worker";self.assertFalse(self.ok())
 def test_stale(self):self.review["plan_hash"]="stale";self.assertFalse(self.ok())
 def test_cycles(self):self.assertFalse(valid_dag({"a":["b"],"b":["a"]}))
 def test_missing_dependency(self):self.assertFalse(valid_dag({"a":["z"]}))
 def test_empty_plan(self):self.plan={};self.state["tasks"]={};self.assertFalse(self.ok())
class Integration(unittest.TestCase):
 def test_catalog(self):
  root=Path(__file__).resolve().parents[1];reg=json.loads((root/"agent/SKILLS.json").read_text())["skills"]
  self.assertEqual(len({x["name"] for x in reg}),len(reg))
  self.assertEqual({x["name"] for x in reg},{"persuasive-communication","intelligent-model-routing","mission-control","agent-task-continuity"})
  for x in reg:
   self.assertTrue((root/x["path"]).is_file())
   self.assertEqual(set(x["phases"])&set(x["excluded_phases"]),set())
 def test_contract(self):
  root=Path(__file__).resolve().parents[1];c=json.loads((root/"acceptance/minimum_contract.json").read_text())
  self.assertEqual(len(c["requirements"]),66);self.assertEqual(sum(len(q["criteria"]) for q in c["requirements"]),156)
if __name__=="__main__":unittest.main()
