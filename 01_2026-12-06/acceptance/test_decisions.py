import unittest,copy
from check_decisions import check,IDS
class DecisionGate(unittest.TestCase):
 def setUp(self):
  self.p={"id":"fixture-plan","requirements":[{"id":i,"criteria":[{"id":i+".1","mandatory":True},{"id":i+".2","mandatory":False}]} for i in sorted(IDS)]}
  def record(i):return {"id":i,"decision":"REUSE","state":"VALIDATED","analysis":"fixture analysis","reason":"fixture reason","evidence":"fixture evidence","alternative":"fixture alternative","impact":"fixture impact","expected":"fixture expected","observed":"fixture observed","version":"v1"}
  self.r={"plan_id":"fixture-plan","version":"v1","security_regression":"PASS","requirements":[dict(record(i),criteria=[record(i+".1"),record(i+".2")]) for i in sorted(IDS)]}
 def test_complete(self):self.assertTrue(check(self.p,self.r)["complete"])
 def test_missing_requirement(self):self.r["requirements"].pop();self.assertFalse(check(self.p,self.r)["complete"])
 def test_duplicate(self):self.r["requirements"].append(self.r["requirements"][0]);self.assertFalse(check(self.p,self.r)["complete"])
 def test_missing_criterion(self):self.r["requirements"][0]["criteria"].pop();self.assertFalse(check(self.p,self.r)["complete"])
 def test_missing_analysis(self):del self.r["requirements"][0]["analysis"];self.assertFalse(check(self.p,self.r)["complete"])
 def test_unjustified_refusal(self):self.r["requirements"][0]["decision"]="REJECT";self.assertFalse(check(self.p,self.r)["complete"])
 def test_false_closed(self):self.r["requirements"][0]["criteria"][0].update(decision="REJECT",state="PARTIAL",next_action="review");self.assertFalse(check(self.p,self.r)["complete"])
 def test_honest_block(self):
  self.r["requirements"][0].update(decision="BLOCKED",state="BLOCKED",next_action="request approved access");x=check(self.p,self.r);self.assertFalse(x["complete"]);self.assertFalse(x["errors"])
 def test_mandatory_na(self):self.r["requirements"][0]["criteria"][0]["state"]="NOT_APPLICABLE";self.assertFalse(check(self.p,self.r)["complete"])
 def test_conditional_na(self):self.r["requirements"][0]["criteria"][1].update(decision="REJECT",state="NOT_APPLICABLE",next_action="reassess if condition changes");self.assertTrue(check(self.p,self.r)["complete"])
 def test_stale(self):self.r["requirements"][0]["criteria"][0]["version"]="old";self.assertFalse(check(self.p,self.r)["complete"])
 def test_missing_security(self):self.r["security_regression"]="FAIL";self.assertFalse(check(self.p,self.r)["complete"])
 def test_wrong_plan(self):self.r["plan_id"]="other";self.assertFalse(check(self.p,self.r)["complete"])
if __name__=="__main__":unittest.main()
