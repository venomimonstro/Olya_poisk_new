import tempfile
import pathlib
import unittest
import relevance_audit as a
import live_search_lab as lab
CASE={"id":"realty-1","group":"realty","query":"купить квартиру","required":[["квартир"],["купить","продаж"]]}
GOOD={"url":"https://homes.example/a","title":"Продажа квартир","snippet":"Квартиры в Москве"}
BAD={"url":"https://cars.example/a","title":"Продажа автомобилей","snippet":"Новые машины"}
def result(hits):
    return {"results":hits,"products":[],"notices":[],"ms":10}
class AuditTests(unittest.TestCase):
    def test_signals_and_comparison(self):
        x=a.audit([CASE],request=lambda q:result([BAD]),pause=lambda n:None)
        y=a.audit([CASE],request=lambda q:result([GOOD]),pause=lambda n:None)
        self.assertEqual(x["cases"]["realty-1"]["status"],"no_full_signal")
        self.assertEqual(y["cases"]["realty-1"]["status"],"top3_signal")
        self.assertEqual(a.compare([CASE],x,y)["changes"][0]["direction"],"improved_signal")
        self.assertFalse(a.signal("15",["150"],""))
        self.assertTrue(a.signal("@example.org",[],"www.example.org"))
        self.assertFalse(a.signal("@example.org",[],"evil-example.org"))
    def test_empty_probe_and_export(self):
        out=a.audit([CASE],request=lambda q:result([]) if q==CASE["query"] else result([GOOD]),pause=lambda n:None)
        self.assertEqual(out["cases"]["realty-1"]["topic_probe"]["matching_original_signals"],1)
        with tempfile.TemporaryDirectory() as d:
            path=pathlib.Path(d)/"out";a.export([CASE],out,path)
            rows=lab.suite(path/"judgment-suite.json");capture=lab.read_json(path/"capture.json")
            lab.validate_run(rows,capture)
            self.assertIsNone(lab.evaluate(rows,capture,lab.read_json(path/"judgments.json"))["summary"]["ndcg_at_10"])
    def test_actual_markup_and_duplicates(self):
        p=a.AuditSERP()
        p.feed('<div class="serp-layout"><article class="product-card"><h3><a href="https://shop.example/a">Товар</a></h3><p class="product-price">100 ₽</p><p class="product-description">Описание</p></article>'+2*'<article class="result-card"><h2><a href="https://homes.example/a">Продажа <mark>квартир</mark></a></h2></article></div>')
        r=p.finish();r["ms"]=2
        v=a.analyze(CASE,r)
        self.assertIn("duplicate_url",v["flags"])
        self.assertEqual(v["products"][0]["price"],"100 ₽")
    def test_full_fixture(self):
        root=pathlib.Path(__file__).resolve().parents[1]
        rows=a.load_cases(root/a.SUITE)
        self.assertEqual(len(rows),246)
        self.assertTrue(any(r["query"]=="авито" for r in rows))
        self.assertEqual(len({r["group"] for r in rows}),24)

    def test_natural_topic_probe(self):
        self.assertEqual(a.topic_probe(CASE),"квартира")
        self.assertEqual(a.topic_probe({"query":"как оформить ипотеку","required":[["ипотек"],["оформ"]]}),"ипотеку оформить")
