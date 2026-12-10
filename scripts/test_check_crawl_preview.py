import unittest
from unittest.mock import patch, MagicMock
import io
import urllib.request
import check_crawl_preview as preview

class PreviewTests(unittest.TestCase):
    def test_read_only_probe(self):
        opener = MagicMock()
        def open_request(req, timeout):
            response = MagicMock()
            response.__enter__.return_value = response
            if req.get_method() == "GET":
                response.status = 200
                response.read.return_value = b'<input name="csrf" value="test-token">'
            else:
                self.assertEqual(req.get_method(), "POST")
                self.assertTrue(req.full_url.endswith("/check-form"))
                response.status = 204
                response.read.return_value = b""
            return response
        opener.open.side_effect = open_request
        with patch("sys.argv", ["check_crawl_preview.py", "192.0.2.1"]), \
             patch("pathlib.Path.read_text", return_value="test-secret"), \
             patch("ssl.create_default_context"), \
             patch("urllib.request.build_opener", return_value=opener), \
             patch("sys.stdout", new_callable=io.StringIO) as output:
            preview.main()
            self.assertIn("GET /: HTTP 200", output.getvalue())
            self.assertIn("POST /check-form: HTTP 204", output.getvalue())
        self.assertEqual(opener.open.call_count, 2)

if __name__ == "__main__":
    unittest.main()
