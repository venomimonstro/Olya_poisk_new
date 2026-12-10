import unittest
import live_search_lab as lab

ROWS = [{"id":"auto-1","group":"auto","query":"BMW"}]
A = {"url":"https://example.org/bmw","title":"BMW","snippet":"Model"}
B = {"url":"https://example.org/flat","title":"Flat","snippet":"Other"}

def run(hits):
    return lab.capture(ROWS,"test",request=lambda q: {"results":hits,"ms":12,"notices":[],"product_count":0},pause=lambda n:None)

class LiveLabTests(unittest.TestCase):
    def test_parser(self):
        p = lab.SERP()
        p.feed('<div class="serp-layout"><article class="product-card"><h3>Product</h3></article><p class="notice">Corrected</p><article class="result-card"><h2><a href="https://example.org/bmw"><mark>BMW</mark> X5</a></h2><p class="snippet">A <mark>model</mark></p></article></div>')
        r=p.finish()
        self.assertEqual(r["product_count"],1)
        self.assertEqual(r["results"],[{"url":A["url"],"title":"BMW X5","snippet":"A model"}])
        self.assertEqual(r["notices"],["Corrected"])
    def test_pool_and_scores(self):
        old,new=run([A,B]),run([B,A])
        j=lab.pool(ROWS,[old,new])
        q=j["queries"]["auto-1"]["urls"]
        q[A["url"]]["grade"]=3
        self.assertIsNone(lab.evaluate(ROWS,new,j)["summary"]["ndcg_at_10"])
        q[B["url"]]["grade"]=0
        out=lab.evaluate(ROWS,new,j,old)
        self.assertEqual(out["summary"]["precision_at_10"],.1)
        self.assertEqual(out["paired_scored_queries"],1)
        self.assertLess(out["paired_ndcg_delta"],0)
        self.assertEqual(len(out["regressions"]),1)
        self.assertEqual(lab.evaluate(ROWS,old,j)["summary"]["ndcg_at_10"],1)
        self.assertEqual(lab.evaluate(ROWS,run([]),j)["summary"]["ndcg_at_10"],0)
    def test_missing_and_failed(self):
        def fail(q): raise OSError("down")
        r=lab.capture(ROWS,"test",request=fail,pause=lambda n:None)
        j=lab.pool(ROWS,[r])
        self.assertEqual(lab.evaluate(ROWS,r,j)["summary"]["errors"],1)
        self.assertIsNone(lab.evaluate(ROWS,r,j)["summary"]["ndcg_at_10"])
        r["suite_sha256"]="wrong"
        with self.assertRaises(ValueError): lab.validate_run(ROWS,r)
    def test_existing_grades_and_invalid_grade(self):
        j=lab.pool(ROWS,[run([A])])
        j["queries"]["auto-1"]["urls"][A["url"]]["grade"]=2
        j=lab.pool(ROWS,[run([B])],j)
        self.assertEqual(j["queries"]["auto-1"]["urls"][A["url"]]["grade"],2)
        j["queries"]["auto-1"]["urls"][B["url"]]["grade"]=True
        with self.assertRaises(ValueError):lab.evaluate(ROWS,run([B]),j)
