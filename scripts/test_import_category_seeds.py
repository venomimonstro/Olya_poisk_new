import json
import pathlib
import tempfile
import unittest
from types import SimpleNamespace
import import_category_seeds as m

class AutoImportTests(unittest.TestCase):
    def test_registration_batches(self):
        calls=[]
        def invoke(args,**kw):
            self.assertEqual(args[1],"import")
            raw=pathlib.Path(args[args.index("-input")+1]).read_text().splitlines()
            calls.append(len(raw))
            return SimpleNamespace(stdout=json.dumps([{"Origin":x,"ID":i+1,"Created":True} for i,x in enumerate(raw)]))
        with tempfile.TemporaryDirectory() as d:
            totals=m.import_origins([f"https://s{i}.ru" for i in range(203)],pathlib.Path(d),False,20,invoke)
        self.assertEqual(calls,[100,100,3])
        self.assertEqual(totals,{"new":203,"existing":0,"queued":0,"capacity":0})

    def test_reviewed_import(self):
        def invoke(args,**kw):
            self.assertEqual(args[1],"import-reviewed")
            self.assertEqual(kw["env"]["AIONET_SOURCE_APPROVAL"],"REVIEWED_CRAWL_AND_REUSE_RIGHTS")
            self.assertEqual(args[-2:],["-limit","20"])
            return SimpleNamespace(stdout=json.dumps({"imported":[{"Origin":"https://a.ru","ID":1,"Created":True},{"Origin":"https://b.ru","ID":2,"Created":False}],"activation":[{"ID":1,"Status":"Добавлен, главная страница в очереди"}]}))
        with tempfile.TemporaryDirectory() as d:
            totals=m.import_origins(["https://a.ru","https://b.ru"],pathlib.Path(d),True,20,invoke)
        self.assertEqual(totals,{"new":1,"existing":1,"queued":1,"capacity":0})

    def test_reject_mismatch(self):
        with self.assertRaises(ValueError):
            m.read_batch_result('[{"Origin":"https://wrong.ru","ID":1,"Created":true}]',["https://a.ru"],False)
