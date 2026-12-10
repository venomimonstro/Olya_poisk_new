import pathlib
import tempfile
import unittest
from types import SimpleNamespace
import activate_category_seeds as a

class ActivationTests(unittest.TestCase):
    def test_exact_input(self):
        with tempfile.TemporaryDirectory() as d:
            p=pathlib.Path(d)/"list"
            p.write_text("https://a.ru\nhttp://b.ru\nhttps://a.ru\n")
            self.assertEqual(a.read_origins(p),["https://a.ru","http://b.ru"])
            for bad in ["https://127.0.0.1","https://a.ru/path","https://a.ru'","https://x.internal"]:
                p.write_text(bad)
                with self.assertRaises(ValueError): a.read_origins(p)
    def test_policy_guard_and_bounded_batches(self):
        calls=[]
        def invoke(args,**kw):
            sql=kw["input"]
            self.assertIn("SET LOCAL ROLE oly_source_admin",sql)
            self.assertIn("site.policy_version=1",sql)
            self.assertIn("a.action='policy'",sql)
            self.assertIn("crawl.seed_source",sql)
            self.assertIn("crawl.set_source_policy",sql)
            self.assertNotIn("UPDATE crawl.origins",sql)
            n=sql.split("INSERT INTO seed_input VALUES ",1)[1].split(";",1)[0].count("https://")
            calls.append(n)
            return SimpleNamespace(stdout=f"t\nqueued\t{n}\n")
        result=a.activate([f"https://s{i}.ru" for i in range(43)],20,invoke)
        self.assertEqual(calls,[20,20,3])
        self.assertEqual(result["queued"],43)
    def test_capacity_stops(self):
        calls=[]
        def invoke(*args,**kw):
            calls.append(1)
            return SimpleNamespace(stdout="t\ncapacity\t20\n")
        self.assertEqual(a.activate([f"https://s{i}.ru" for i in range(42)],20,invoke)["capacity"],20)
        self.assertEqual(len(calls),1)
