import gzip
import pathlib
import tempfile
import unittest
from unittest.mock import patch
from import_commoncrawl_ru import parse_line,run
class ImportTests(unittest.TestCase):
    def test_filter(self):
        for raw,want in [(b"1\tru.example\t2\n","example.ru"),(b"2\tsu.test\t1","test.su"),(b"3\txn--p1ai.xn--e1afmkfd\t1","xn--e1afmkfd.xn--p1ai"),("4\txн--p1ai.пример\t1".encode(),None),(b"1\tcom.example\t1",None),(b"1\tru.example.sub\t2",None),(b"1\tru.-bad\t1",None),(b"1\tru.a'bad\t1",None),(b"1\tru.example\tbad",None)]:
            self.assertEqual(parse_line(raw),want)
    def test_stream(self):
        with tempfile.TemporaryDirectory() as d:
            p=pathlib.Path(d)/"graph.gz"
            with gzip.open(p,"wb") as out:out.write(b"1\tru.first\t1\n2\tcom.example\t1\n3\tru.second\t2\n")
            with patch("import_commoncrawl_ru.insert_batch",side_effect=lambda hosts:len(hosts)) as insert:
                self.assertEqual(run(p,2),2)
                insert.assert_called_once_with(["first.ru","second.ru"])
