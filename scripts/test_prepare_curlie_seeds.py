import tempfile
import io
import tarfile
import pathlib
import unittest
from unittest.mock import patch
from prepare_curlie_seeds import origin,main,records

class SeedsTests(unittest.TestCase):
    def test_origin(self):
        self.assertEqual(origin("https://example.ru/cars",("ru",)),"https://example.ru")
        self.assertIsNone(origin("https://yandex.ru/",("ru",)))
        self.assertIsNone(origin("http://127.0.0.1",()))
        self.assertIsNone(origin("https://example.com/",("ru",)))
    def test_batch(self):
        with tempfile.TemporaryDirectory() as d:
            root=pathlib.Path(d)
            source=root/"sites-c.tsv"
            source.write_text("1\thttps://example.ru/cars\n2\thttps://example.ru/news\n3\thttps://example.org/\n",encoding="utf-8")
            output=root/"out"
            with patch("sys.argv",["prepare_curlie_seeds.py",str(source),str(output)]):
                main()
            self.assertEqual((output/"batch-0001.txt").read_text(),"https://example.ru\n")
            self.assertIn("CC BY 3.0",(output/"SOURCE.txt").read_text())
    def test_streamed_archive(self):
        with tempfile.TemporaryDirectory() as d:
            path=pathlib.Path(d)/"directory.tar.gz"
            data="https://example.ru/\tОписание\n".encode("utf-8-sig")
            with tarfile.open(path,"w:gz") as t:
                info=tarfile.TarInfo("rdf-World-c.tsv");info.size=len(data);t.addfile(info,io.BytesIO(data))
            self.assertEqual(list(records(path)),[["https://example.ru/","Описание"]])
