import unittest
from render_aionet_domain_vhosts import render

class Vhosts(unittest.TestCase):
    def test_wildcard_only(self):
        tpl="server {\n    listen 80;\n}"
        self.assertEqual(render(tpl,"    listen 80 default_server;\n","45.144.177.99",80),tpl)
    def test_explicit_group(self):
        tpl="server {\n    listen 443 ssl;\n}"
        result=render(tpl,"    listen 45.144.177.99:443 ssl default_server;\n    listen 127.0.0.1:443 ssl;\n","45.144.177.99",443)
        self.assertIn("listen 45.144.177.99:443 ssl;",result)
        self.assertIn("listen 127.0.0.1:443 ssl;",result)
        self.assertNotIn("default_server",result)
    def test_unrelated_listener(self):
        tpl="server {\n    listen 80;\n}"
        self.assertEqual(render(tpl,"    listen 45.144.177.99:8080;\n    listen 10.0.0.1:80;\n","45.144.177.99",80),tpl)

    def test_local_nat_listener(self):
        tpl="server {\n    listen 80;\n}"
        result=render(tpl,"    listen 10.0.0.5:80 default_server;\n","45.144.177.99",80,["10.0.0.5"])
        self.assertIn("listen 10.0.0.5:80;",result)
