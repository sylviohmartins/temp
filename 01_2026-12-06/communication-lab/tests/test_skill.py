import json,sys,unittest,tempfile,subprocess
from pathlib import Path
R=Path(__file__).resolve().parents[1];sys.path[:0]=[str(R.parent/'skills/persuasive-communication/scripts'),str(R/'tools')]
from validate_output import validate,estimate_x,contains,urls
from analyze_text import analyze
from check_structure import check
class TestSkill(unittest.TestCase):
 def test_structure(self): self.assertTrue(check()['pass'])
 def test_word_boundary(self): self.assertFalse(contains('120%','20%'))
 def test_url_case(self): self.assertFalse(validate('https://example.com/docs',{'urls':['https://example.com/Docs']})['pass_literal'])
 def test_url_punctuation(self): self.assertEqual(urls('veja https://example.com/Docs.'),['https://example.com/Docs'])
 def test_capitalization(self): self.assertTrue(validate('a API usa Java e `getUserId`.',{'allowed_case':['Java']})['pass_literal']);self.assertFalse(validate('Conheça a API.',{})['pass_literal'])
 def test_unicode(self): self.assertEqual(estimate_x('á漢'),3); self.assertEqual(estimate_x('a\u0301'),1)
 def test_url_weight(self): self.assertEqual(estimate_x('https://example.com/Docs'),23)
 def test_tweet_uncertainty(self): self.assertFalse(validate('abc',{'tweet':True})['certified'])
 def test_hard_limit(self): self.assertFalse(validate('abcdef',{'max_chars':5})['pass_literal'])
 def test_empty(self): self.assertFalse(validate('',{})['pass_literal'])
 def test_forbidden(self): self.assertFalse(validate('100% garantido',{'forbidden':['100% garantido']})['pass_literal'])
 def test_analyze(self): self.assertEqual(analyze('abc','abcdef')['compression'],.5)
 def test_semantic_limitation(self): self.assertTrue(validate('exige cartão, não sem cartão',{'required':[{'id':'a','alternatives':['sem cartão']}]})['pass_literal'])
 def test_dataset(self):
  cases=[json.loads(x) for x in (R/'evals/datasets/cases.jsonl').read_text().splitlines()];self.assertEqual(len(cases),300);self.assertEqual(len({x['id'] for x in cases}),300);self.assertEqual(len({x['family'] for x in cases}),50)
  for f in {x['family'] for x in cases}: self.assertEqual(len({x['split'] for x in cases if x['family']==f}),1)
 def test_fixtures(self):
  for line in (R/'evals/datasets/cases.jsonl').read_text().splitlines():
   c=json.loads(line)
   with self.subTest(id=c['id']): self.assertTrue(validate(c['fixture_good'],c)['pass_literal'],validate(c['fixture_good'],c))
 def test_install_isolated(self):
  with tempfile.TemporaryDirectory() as d:
   for agent,folder in [('codex','.agents'),('claude','.claude')]:
    cmd=[sys.executable,str(R/'tools/install.py'),agent,'--project',d];self.assertEqual(subprocess.run(cmd,capture_output=True).returncode,0);self.assertTrue((Path(d)/folder/'skills/persuasive-communication/SKILL.md').is_file());self.assertNotEqual(subprocess.run(cmd,capture_output=True).returncode,0)
if __name__=='__main__':unittest.main()
