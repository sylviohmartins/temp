import unittest
from src.processor import process
class TestProcessor(unittest.TestCase):
    def test_normal(self): self.assertEqual(process({"id":" A "})["key"],"a")
    def test_bad(self):
        with self.assertRaises(ValueError): process({"malformed":True})
if __name__=="__main__": unittest.main()
