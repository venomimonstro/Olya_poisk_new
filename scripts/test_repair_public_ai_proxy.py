import unittest
from repair_public_ai_proxy import repair, public_blocks, ZONE

class PublicAIProxyTests(unittest.TestCase):
    def setUp(self):
        self.ip = "192.0.2.1"
        self.private = """server {
    listen 8443 ssl;
    server_name 192.0.2.1;
    location = /ai-admin { proxy_pass http://127.0.0.1:8092; }
}
"""
        self.public = """server {
    listen 443 ssl;
    server_name 192.0.2.1;
    location = /ai { return 404; }
    location / { proxy_pass http://127.0.0.1:8080; }
}
"""
    def test_repair(self):
        out = repair(self.private+self.public,self.ip)
        self.assertIn(self.private,out)
        body = list(public_blocks(out,self.ip))[0][2]
        self.assertEqual(body.count("proxy_pass http://127.0.0.1:8092;"),3)
        self.assertIn("X-Aionet-Client-IP $remote_addr",body)
        self.assertIn("location / { proxy_pass http://127.0.0.1:8080; }",body)
        self.assertNotIn("location = /ai { return 404;",body)
        self.assertNotIn("/ai-admin",body)
    def test_repeat(self):
        first = repair(self.public,self.ip)
        second = repair(first,self.ip)
        self.assertEqual(second.count("zone="+ZONE+":1m"),1)
        self.assertEqual(second.count("location = /ai {"),1)
        self.assertEqual(second.count("location = /ai/chat.js {"),1)
    def test_missing_or_duplicate(self):
        for text in (self.private,self.public+self.public):
            with self.assertRaises(ValueError):
                repair(text,self.ip)

if __name__ == "__main__":
    unittest.main()
