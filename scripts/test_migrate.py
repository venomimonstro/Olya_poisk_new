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
    def test_repository(self):
        rows = migrate.migrations(migrate.ROOT / "db/migrations")
        self.assertGreaterEqual(len(rows), 21)
        self.assertEqual(len(migrate.migrations(migrate.ROOT / "db/modules/maps")), 1)

if __name__ == "__main__":
    unittest.main()
