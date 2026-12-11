import pathlib
import tempfile
import unittest
from import_blocked_hosts import read_hosts

class HostInputTest(unittest.TestCase):
    def test_scope(self):
        with tempfile.TemporaryDirectory() as d:
            p=pathlib.Path(d)/"hosts.txt"
            p.write_text("example.org\nwww.example.org\nother.example.org\n",encoding="utf-8")
            self.assertEqual(read_hosts(p),["example.org","other.example.org"])
            for bad in ("https://example.org/path","*.example.org","127.0.0.1","bad..example.org"):
                p.write_text(bad,encoding="utf-8")
                with self.assertRaises(ValueError):
                    read_hosts(p)
