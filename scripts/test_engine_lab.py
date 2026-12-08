import json
import pathlib
import tempfile
import unittest
import engine_lab as lab


class EngineLabTest(unittest.TestCase):
    def test_snapshot_and_results(self):
        with tempfile.TemporaryDirectory() as tmp:
            root=pathlib.Path(tmp)
            corpus,queries=root/'corpus',root/'queries'
            corpus.write_text('\n'.join(json.dumps(row) for row in [
                {'id':1,'title':'ремонт','body':'квартиры'},
                {'id':2,'title':'купить','body':'ноутбук'}]))
            queries.write_text(json.dumps({'id':7,'query':'ремонт','grades':{'1':3,'2':0}}))
            docs,qs,digest=lab.prepare(corpus,queries)
            run={'profile':lab.PROFILE,'digest':digest,'engine':'manticore','results':{'7':[1]}}
            self.assertEqual(lab.evaluate(docs,qs,digest,run)['ndcg10'],1)
            for ids in ([2],[3],[1,1]):
                run['results']['7']=ids
                with self.assertRaises(ValueError):
                    lab.evaluate(docs,qs,digest,run)
            run['results']={}
            with self.assertRaises(ValueError):
                lab.evaluate(docs,qs,digest,run)
            self.assertEqual(lab.trec_rows(b'7 Q0 1 1 3.5 run\n',7,docs,qs[7]),[1])
            with self.assertRaises(ValueError):
                lab.trec_rows(b'7 Q0 1 1 nan run\n',7,docs,qs[7])
            dest=root/'export'
            lab.export(docs,qs,digest,dest)
            self.assertEqual(json.loads((dest/'manifest.json').read_text())['digest'],digest)
            with self.assertRaises(FileExistsError):
                lab.export(docs,qs,digest,dest)


if __name__=='__main__':
    unittest.main()
