#!/usr/bin/env python3
"""Apply immutable, trusted OLY migrations via psql in one transaction.

Use only a dedicated staging database or an explicitly approved maintenance
window. No password is accepted on the command line. No runtime role is used.
"""
import argparse
import hashlib
import os
import pathlib
import re
import stat
import subprocess
import sys

from migration_checks import check_dollar_quotes

ROOT = pathlib.Path(__file__).resolve().parents[1]
NAME = re.compile(r"[0-9]{4}_[a-z0-9_]+\.sql")
SERVICE = re.compile(r"[a-zA-Z0-9_-]{1,64}")

def migrations(directory):
    items = sorted(directory.glob("*.sql"))
    if not items:
        raise ValueError("migration directory empty")
    out = []
    for expected, p in enumerate(items, 1):
        if not NAME.fullmatch(p.name) or int(p.name[:4]) != expected or p.is_symlink():
            raise ValueError("invalid or noncontiguous migration sequence")
        data = p.read_bytes()
        if not 0 < len(data) <= 1024 * 1024:
            raise ValueError("invalid migration size")
        lines = data.decode("utf-8").splitlines()
        meaningful = [i for i, line in enumerate(lines) if line.strip() and not line.lstrip().startswith("--")]
        if not meaningful or lines[meaningful[0]].strip() != "BEGIN;" or lines[meaningful[-1]].strip() != "COMMIT;":
            raise ValueError("migration requires outer BEGIN/COMMIT")
        body = lines[meaningful[0] + 1:meaningful[-1]]
        if any(line.lstrip().startswith("\\") or re.fullmatch(r"\s*(BEGIN|COMMIT|ROLLBACK);\s*", line, re.I) for line in body):
            raise ValueError("nested transaction or psql command forbidden")
        check_dollar_quotes("\n".join(body))
        out.append((p.name, hashlib.sha256(data).hexdigest(), "\n".join(body)))
    return out

def build_script(core, maps=None):
    chunks = [r"\set ON_ERROR_STOP on", "SET LOCAL lock_timeout='5s';", "SET LOCAL statement_timeout='5min';",
              "SELECT pg_catalog.pg_advisory_xact_lock(187823106, 1);",
              "CREATE SCHEMA IF NOT EXISTS oly_meta;", "REVOKE ALL ON SCHEMA oly_meta FROM PUBLIC;",
              """CREATE TABLE IF NOT EXISTS oly_meta.migrations(
module text NOT NULL, name text NOT NULL, sha256 text NOT NULL,
applied_at timestamptz NOT NULL DEFAULT clock_timestamp(), PRIMARY KEY(module,name));""",
              "REVOKE ALL ON oly_meta.migrations FROM PUBLIC;"]
    groups = [("core", core)]
    if maps is not None:
        groups.append(("maps", maps))
    for module, rows in groups:
        names = ",".join("'" + name + "'" for name, _, _ in rows)
        chunks.append("DO $$ BEGIN IF EXISTS(SELECT 1 FROM oly_meta.migrations WHERE module='" + module +
                      "' AND name NOT IN (" + names + ")) THEN RAISE EXCEPTION 'unknown migration in database'; END IF; END $$;")
        for name, digest, body in rows:
            predicate = "module='" + module + "' AND name='" + name + "'"
            chunks.append("DO $$ BEGIN IF EXISTS(SELECT 1 FROM oly_meta.migrations WHERE " + predicate +
                          " AND sha256<>'" + digest + "') THEN RAISE EXCEPTION 'migration checksum mismatch'; END IF; END $$;")
            chunks.append("SELECT NOT EXISTS(SELECT 1 FROM oly_meta.migrations WHERE " + predicate + r") AS oly_apply \gset")
            chunks.extend([r"\if :oly_apply", "\\echo Applying " + module + "/" + name, body,
                           "INSERT INTO oly_meta.migrations(module,name,sha256) VALUES('" + module + "','" + name + "','" + digest + "');",
                           r"\endif"])
    return "\n".join(chunks) + "\n"

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--maps", action="store_true")
    parser.add_argument("--plan", action="store_true", help="print ordered filenames and checksums; no DB connection")
    parser.add_argument("--apply", action="store_true")
    args = parser.parse_args()
    if args.plan == args.apply:
        parser.error("select exactly one of --plan or --apply")
    core = migrations(ROOT / "db/migrations")
    maps = migrations(ROOT / "db/modules/maps") if args.maps else None
    if args.plan:
        for module, rows in [("core", core), ("maps", maps or [])]:
            for name, digest, _ in rows:
                print(module, name, digest)
        return 0
    service = os.environ.get("PGSERVICE", "")
    conf = pathlib.Path(os.environ.get("PGSERVICEFILE", ""))
    if not SERVICE.fullmatch(service) or not conf.is_absolute() or conf.is_symlink() or not conf.is_file() or conf.stat().st_mode & 0o077:
        raise ValueError("PGSERVICE and private absolute PGSERVICEFILE required")
    if os.environ.get("OLY_MIGRATION_CONFIRM") != "REVIEWED_BACKUP_AND_MAINTENANCE":
        raise ValueError("explicit maintenance confirmation required")
    if any(os.environ.get(k) for k in ("PGPASSWORD", "PGHOST", "PGPORT", "PGDATABASE", "PGUSER", "PGOPTIONS")):
        raise ValueError("use only the reviewed service configuration")
    result = subprocess.run(["psql", "-X", "--no-password", "--single-transaction", "-v", "ON_ERROR_STOP=1",
                             "--dbname=service=" + service, "--file=-"], input=build_script(core, maps), text=True, check=False)
    return result.returncode

if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, OSError, UnicodeError) as exc:
        print("Migration refused:", str(exc), file=sys.stderr)
        sys.exit(1)
