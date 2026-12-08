import http.server
import json
import pathlib
import tempfile
import threading
import unittest

import load_api

TOKEN = 'oly_' + '0' * 16 + '.' + 'A' * 43


class TestAPI(unittest.TestCase):
    def test_quota(self):
        load_api.preflight(20, 120, 10000, 50000)
        for args in [(20, 7200, 100000, 50000), (20, 86400, 100000, 50000), (1, 1, 100001, 50000), (1, 1, 1, 0)]:
            with self.subTest(args=args), self.assertRaises(ValueError):
                load_api.preflight(*args)

    def test_key_file(self):
        with tempfile.TemporaryDirectory() as root:
            p = pathlib.Path(root) / 'key'
            p.write_text(TOKEN + '\n')
            p.chmod(0o600)
            self.assertEqual(load_api.read_token(p), TOKEN)
            p.chmod(0o644)
            with self.assertRaises(ValueError):
                load_api.read_token(p)
            p.chmod(0o600)
            alias = p.with_name('alias')
            alias.symlink_to(p)
            with self.assertRaises(OSError):
                load_api.read_token(alias)
        with self.assertRaises(ValueError):
            load_api.validate_token(TOKEN[:-1] + 'B')

    def test_result_scope(self):
        row = {'url': 'https://example.org/a', 'title': 'Title', 'snippet': 'Snippet'}
        def check(rows):
            return load_api.validate_result(json.dumps({'results': rows}).encode(), 'example.org')
        self.assertTrue(check([row]))
        self.assertTrue(check([]))
        self.assertFalse(check([row, row]))
        for url in ('http://example.org/a', 'https://example.org.evil.test/a', 'https://evil.test@example.org/a', 'https://example.org:443/a'):
            self.assertFalse(check([{**row, 'url': url}]))
        self.assertFalse(check(None))
        self.assertFalse(load_api.validate_result(b'not json', 'example.org'))

    def test_http_contract(self):
        class Handler(http.server.BaseHTTPRequestHandler):
            def do_POST(self):
                valid = (self.path == '/v1/site-search' and self.headers['Authorization'] == 'Bearer ' + TOKEN and
                         json.loads(self.rfile.read(int(self.headers['Content-Length']))) == {'query': 'test'})
                self.send_response(200 if valid else 403)
                self.send_header('Content-Type', 'application/json; charset=utf-8')
                self.end_headers()
                self.wfile.write(b'{"results":[]}')
            def log_message(self, *args):
                pass
        server = http.server.ThreadingHTTPServer(('127.0.0.1', 0), Handler)
        thread = threading.Thread(target=server.serve_forever)
        thread.start()
        try:
            result = load_api.run('127.0.0.1', server.server_port, ['test'], 2, 1, 2, TOKEN, 'example.org', 2, 2)
            self.assertEqual(result['success'], 2)
            self.assertTrue(result['api_gate'])
            self.assertFalse(result['full_s17_acceptance'])
            self.assertNotIn(TOKEN, json.dumps(result))
            with self.assertRaises(ValueError):
                load_api.run('192.0.2.1', 80, ['test'], 1, 1, 1, TOKEN, 'example.org', 1, 1)
        finally:
            server.shutdown()
            server.server_close()
            thread.join()


if __name__ == '__main__':
    unittest.main()
