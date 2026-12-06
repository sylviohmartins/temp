import unittest,tempfile,sqlite3
from contextlib import closing
from pathlib import Path
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime,timezone
from registry import init,issue,make_protocol,validate,MAX
class ProtocolTest(unittest.TestCase):
 def setUp(self):
  self.tmp=tempfile.TemporaryDirectory();self.db=Path(self.tmp.name)/"registry.db";init(self.db)
  self.t=datetime(2026,12,6,15,tzinfo=timezone.utc)
 def tearDown(self):self.tmp.cleanup()
 def test_vector(self):self.assertEqual(make_protocol("20261206",42),"20261206000000004209")
 def test_mask(self):self.assertTrue(validate("20261206.0000000042-09"))
 def test_all_single_digit_mutations(self):
  p=make_protocol("20261206",42)
  for i,c in enumerate(p):
   for v in "0123456789":
    if v!=c:self.assertFalse(validate(p[:i]+v+p[i+1:]))
 def test_bad_dates(self):
  for d in ["20260229","20261301","20260001","20261232"]:
   with self.assertRaises(ValueError):make_protocol(d,1)
 def test_bounds(self):
  self.assertTrue(validate(make_protocol("20240229",MAX)))
  for v in [0,MAX+1,-1,True]:
   with self.assertRaises(ValueError):make_protocol("20261206",v)
 def test_type(self):self.assertFalse(validate(20261206000000004209))
 def test_concurrency(self):
  with ThreadPoolExecutor(max_workers=16) as e:
   ids=list(e.map(lambda i:issue(self.db,str(i),"case","squad-"+str(i%7),now=self.t),range(200)))
  self.assertEqual(len(set(ids)),200);self.assertEqual(sorted(int(x[8:18]) for x in ids),list(range(1,201)))
 def test_retry_concurrency(self):
  with ThreadPoolExecutor(max_workers=16) as e:ids=list(e.map(lambda _:issue(self.db,"same","case","one",now=self.t),range(32)))
  self.assertEqual(len(set(ids)),1)
  self.assertEqual(int(issue(self.db,"next","case","two")[8:18]),2)
 def test_conflict(self):
  issue(self.db,"same","case","one")
  with self.assertRaises(ValueError):issue(self.db,"same","case","two")
 def test_new_run(self):
  case=issue(self.db,"case","case","one")
  run=issue(self.db,"run","run","one",case)
  run2=issue(self.db,"run2","run","one",case)
  self.assertEqual(len({case,run,run2}),3)
  self.assertEqual(run,issue(self.db,"run","run","one",case))
 def test_scope_parent(self):
  case=issue(self.db,"case","case","one")
  with self.assertRaises(ValueError):issue(self.db,"run","run","two",case)
 def test_midnight_and_year(self):
  a=issue(self.db,"a","case","one",now=datetime(2026,12,31,23,59,tzinfo=timezone.utc))
  b=issue(self.db,"b","case","two",now=datetime(2027,1,1,3,0,tzinfo=timezone.utc))
  self.assertEqual((a[:8],b[:8]),("20261231","20270101"));self.assertEqual(int(b[8:18]),2)
  self.assertEqual(a,issue(self.db,"a","case","one",now=datetime(2027,1,2,tzinfo=timezone.utc)))
 def test_cancel_no_reuse(self):
  a=issue(self.db,"a","case","one")
  with closing(sqlite3.connect(self.db)) as c, c:c.execute("UPDATE records SET state='CANCELLED' WHERE protocol=?",(a,))
  b=issue(self.db,"b","case","one")
  self.assertEqual(int(b[8:18]),2);self.assertEqual(a,issue(self.db,"a","case","one"))
 def test_exhaustion(self):
  with closing(sqlite3.connect(self.db)) as c, c:c.execute("UPDATE counter SET high=?",(MAX,))
  with self.assertRaises(ValueError):issue(self.db,"new","case","one")
 def test_reopen(self):
  a=issue(self.db,"a","case","one");init(self.db)
  self.assertEqual(a,issue(self.db,"a","case","one"))
  self.assertEqual(int(issue(self.db,"b","case","two")[8:18]),2)
if __name__=="__main__":unittest.main()
