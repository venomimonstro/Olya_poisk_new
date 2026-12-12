import pathlib
import tempfile
import unittest
from unittest.mock import patch
from download_commoncrawl_ru import download, FILENAME, MIRRORS, KEY

class DownloadTests(unittest.TestCase):
    def run_case(self, replies, expected_error=None):
        with tempfile.TemporaryDirectory() as d:
            dest = pathlib.Path(d) / FILENAME
            seen = []
            def transfer(url, part):
                seen.append((url,part.name))
                code,status = replies[len(seen)-1]
                if code == 0:
                    part.write_bytes(b"fixture")
                return code,status
            with patch("download_commoncrawl_ru.shutil.disk_usage") as disk, patch("download_commoncrawl_ru.transfer",side_effect=transfer), patch("download_commoncrawl_ru.validate"), patch("download_commoncrawl_ru.time.sleep"):
                disk.return_value.free = 8 * (1 << 30)
                if expected_error:
                    with self.assertRaisesRegex(RuntimeError, expected_error):
                        download(dest)
                    self.assertFalse(dest.exists())
                else:
                    download(dest)
                    self.assertEqual(dest.read_bytes(),b"fixture")
            return seen
    def test_503_failover(self):
        seen=self.run_case([(22,503),(22,503),(0,200)])
        self.assertEqual([x[0] for x in seen],[MIRRORS[0]+KEY,MIRRORS[0]+KEY,MIRRORS[1]+KEY])
        self.assertNotEqual(seen[0][1],seen[-1][1])
    def test_access_denied(self):
        for status in (401,403,429):
            self.assertEqual(len(self.run_case([(22,status)],"restriction")),1)
    def test_all_unavailable(self):
        self.assertEqual(len(self.run_case([(22,503)]*4,"temporarily unavailable")),4)
    def test_success(self):
        self.assertEqual(len(self.run_case([(0,200)])),1)
