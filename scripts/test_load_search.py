import http.server
import threading
import unittest
import load_search

class TestLoad(unittest.TestCase):
    def test_local_smoke(self):
        class Handler(http.server.BaseHTTPRequestHandler):
            def do_GET(self):
                self.send_response(200)
                self.send_header("Content-Type","text/html")
                self.end_headers()
                self.wfile.write(b"<html><title>AIONET search</title></html>")
            def log_message(self,*args):
                pass
        server=http.server.ThreadingHTTPServer(("127.0.0.1",0),Handler)
        thread=threading.Thread(target=server.serve_forever)
        thread.start()
        try:
            result=load_search.run("127.0.0.1",server.server_port,["test"],2,1,2)
            self.assertEqual(result["target"],2)
            self.assertEqual(result["success"],2)
            self.assertTrue(result["ssr_gate"])
            self.assertEqual(result["attempted_latency_overflow"],0)
        finally:
            server.shutdown()
            server.server_close()
            thread.join()

    def test_remote_denied(self):
        with self.assertRaises(ValueError):
            load_search.run("192.0.2.1",80,["test"],1,1,1)

    def test_bounded_histogram(self):
        h=load_search.Histogram()
        self.assertIsNone(h.percentile(.95))
        for n in range(100):
            h.add(n+.1)
        self.assertEqual(h.percentile(.95),95)
        self.assertEqual(h.percentile(.99),99)
        for _ in range(10):
            h.add(10001)
        self.assertEqual(h.overflow,10)
        self.assertIsNone(h.percentile(.95))
        self.assertEqual(len(h.bins),10001)

    def test_invalid_profile(self):
        for queries,duration in [(['a'],86401),([''],1),(['a'*257],1)]:
            with self.subTest(queries=queries,duration=duration),self.assertRaises(ValueError):
                load_search.run('127.0.0.1',80,queries,1,duration,1)

if __name__=="__main__":
    unittest.main()
