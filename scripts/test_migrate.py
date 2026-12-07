import pathlib
import tempfile
import unittest
import migrate

class TestMigration(unittest.TestCase):
    def test_build(self):
        with tempfile.TemporaryDirectory() as tmp:
            p = pathlib.Path(tmp)
            (p / "0001_example.sql").write_text("-- comment\nBEGIN;\nCREATE TABLE example(x int);\nCOMMIT;\n")
            rows = migrate.migrations(p)
            sql = migrate.build_script(rows)
            self.assertEqual(len(rows), 1)
            self.assertIn("CREATE TABLE example(x int);", sql)
            self.assertIn(rows[0][1], sql)
            self.assertIn("pg_advisory_xact_lock", sql)
            self.assertIn(r"\if :oly_apply", sql)
            self.assertNotIn("\nBEGIN;\n", sql)
    def test_reject(self):
        for name, text in [("0002_gap.sql", "BEGIN;\nSELECT 1;\nCOMMIT;"),
                           ("0001_bad.sql", "BEGIN;\n\\! echo bad\nCOMMIT;"),
                           ("0001_bad.sql", "BEGIN;\nROLLBACK;\nCOMMIT;")]:
            with tempfile.TemporaryDirectory() as tmp:
                p = pathlib.Path(tmp)
                (p / name).write_text(text)
                with self.assertRaises(ValueError):
                    migrate.migrations(p)
    def test_duplicate_number(self):
        with tempfile.TemporaryDirectory() as tmp:
            p = pathlib.Path(tmp)
            for name in ("0001_first.sql", "0001_second.sql"):
                (p / name).write_text("BEGIN;\nSELECT 1;\nCOMMIT;\n")
            with self.assertRaisesRegex(ValueError, "noncontiguous"):
                migrate.migrations(p)

    def test_repository(self):
        rows = migrate.migrations(migrate.ROOT / "db/migrations")
        self.assertGreaterEqual(len(rows), 37)
        self.assertEqual([row[0] for row in rows[30:37]], [
            "0031_api_key_lifecycle.sql", "0032_api_access_gate.sql",
            "0033_plan_provisioning.sql", "0034_sitemap_jobs.sql",
            "0035_page_etag.sql", "0036_paused_crawl_jobs.sql",
            "0037_paused_coverage.sql",
        ])
        self.assertEqual(len(migrate.migrations(migrate.ROOT / "db/modules/maps")), 1)

if __name__ == "__main__":
    unittest.main()
