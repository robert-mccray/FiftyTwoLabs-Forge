"""Synthetic bridge integration tests; no real Forge home is used."""
import concurrent.futures
from contextlib import closing
import json
import pathlib
import runpy
import sqlite3
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

BRIDGE = pathlib.Path(__file__).with_name("bridge.py")
ID = "a" * 32
START = "2026-01-01T00:00:00.000000001Z"
FINISH = "2026-01-01T00:00:00.000000002Z"


class StorageTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = pathlib.Path(self.temp.name)
        self.db = self.root / "forge.sqlite3"
        self.service = {"schemaVersion": "forge.service/v1", "name": "sample-api",
                        "owner": "sample-team", "template": "sample-http-service@1",
                        "environment": "local", "adapters": ["sample-http@1"], "root": str(self.root)}
        self.running = {"schemaVersion": "forge.evidence/v1", "id": ID, "service": "sample-api",
                        "adapter": "sample-http@1", "started": START, "state": "running",
                        "outcome": "pending", "scope": "synthetic test"}
        self.passed = dict(self.running, state="succeeded", outcome="passed", finished=FINISH,
                           template_sha256="b" * 64, metrics={"requests": 20, "p95_ms": 1.5,
                                                                  "requests_per_second": 3.5})

    def call(self, op, data=None, ok=True, path=None):
        result = subprocess.run([sys.executable, "-I", "-B", str(BRIDGE)], text=True,
                                 input=json.dumps({"db": str(path or self.db), "op": op, "data": data}),
                                 capture_output=True, timeout=12)
        self.assertEqual(result.returncode == 0, ok, result.stderr)
        return json.loads(result.stdout) if ok else None

    def legacy(self, run=None):
        with closing(sqlite3.connect(self.db)) as db, db:
            db.execute("CREATE TABLE services (name TEXT PRIMARY KEY, payload TEXT NOT NULL)")
            db.execute("""CREATE TABLE runs (id TEXT PRIMARY KEY, service TEXT NOT NULL REFERENCES services(name),
                        started TEXT NOT NULL, state TEXT NOT NULL CHECK(state IN ('running','succeeded','failed','cancelled')),
                        payload TEXT NOT NULL)""")
            db.execute("CREATE INDEX runs_service_started ON runs(service, started DESC)")
            db.execute("PRAGMA user_version=1")
            db.execute("INSERT INTO services VALUES (?,?)", (self.service["name"], json.dumps(self.service)))
            if run:
                db.execute("INSERT INTO runs VALUES (?,?,?,?,?)",
                           (run["id"], run["service"], run["started"], run["state"], json.dumps(run)))

    def read(self, op, data=None, ok=True):
        result = subprocess.run([sys.executable, "-I", "-B", str(BRIDGE)], text=True,
                                input=json.dumps({"db": str(self.db), "op": op, "data": data, "readOnly": True}),
                                capture_output=True, timeout=12)
        self.assertEqual(result.returncode == 0, ok, result.stderr)
        return json.loads(result.stdout) if ok else None

    def files(self):
        return {p.name: p.read_bytes() for p in self.root.iterdir()}

    def test_read_only_never_changes_state(self):
        self.read("services", ok=False)
        self.assertEqual(self.files(), {})
        self.legacy(self.passed)
        before = self.files()
        self.assertEqual(self.read("service", {"name": "sample-api"}), {"schema": 1, "result": None})
        self.assertEqual(self.files(), before)
        self.call("services")
        before = self.files()
        self.assertEqual(self.read("service", {"name": "sample-api"}), {"schema": 2, "result": self.service})
        self.assertEqual(self.read("run", {"id": ID}), {"schema": 2, "result": self.passed})
        for op, data in (("register", dict(self.service, name="other-api")), ("start", dict(self.running, id="c" * 32)),
                         ("finish", self.passed), ("doctor", None)):
            self.read(op, data, ok=False)
        self.assertEqual(self.files(), before)

    def test_registry_and_durable_lifecycle(self):
        self.assertEqual(self.call("services"), [])
        self.assertIsNone(self.call("service", {"name": "missing"}))
        self.assertEqual(self.call("register", self.service), self.service)
        self.call("register", dict(self.service, owner="changed"), ok=False)
        self.assertEqual(self.call("service", {"name": "sample-api"}), self.service)
        self.assertEqual(self.call("services"), [self.service])
        self.call("start", dict(self.running, service="missing"), ok=False)
        self.assertEqual(self.call("start", self.running), self.running)
        self.call("start", self.running, ok=False)
        self.assertEqual(self.call("run", {"id": ID}), self.running)
        self.call("finish", dict(self.passed, started="2025-01-01T00:00:00.000000000Z"), ok=False)
        self.call("finish", dict(self.passed, scope="changed"), ok=False)
        self.call("finish", self.running, ok=False)
        self.assertEqual(self.call("run", {"id": ID}), self.running)
        self.assertEqual(self.call("finish", self.passed), self.passed)
        self.call("finish", self.passed, ok=False)
        self.assertEqual(self.call("runs"), [self.passed])
        with closing(sqlite3.connect(self.db)) as db, db:
            self.assertEqual(db.execute("PRAGMA user_version").fetchone()[0], 2)
            with self.assertRaises(sqlite3.IntegrityError):
                db.execute("UPDATE runs SET outcome='error'")

    def test_bad_records_are_rejected(self):
        for key, value in [("name", "UPPER"), ("owner", ""), ("root", "relative"),
                           ("adapters", ["shell"]), ("secret", "synthetic")]:
            self.call("register", dict(self.service, **{key: value}), ok=False)
        self.call("register", self.service)
        for key, value in [("id", "bad"), ("started", "2026-02-30T00:00:00.000000000Z"),
                           ("outcome", "passed"), ("reason", "not running"), ("metrics", None)]:
            self.call("start", dict(self.running, **{key: value}), ok=False)
        self.call("start", self.running)
        for key, value in [("state", "failed"), ("outcome", "pending"),
                           ("finished", "2026-01-01T00:00:00.000000000Z"),
                           ("template_sha256", "bad"), ("metrics", {"requests": True}),
                           ("reason", "not passed")]:
            self.call("finish", dict(self.passed, **{key: value}), ok=False)
        self.assertEqual(self.call("run", {"id": ID}), self.running)

    def test_each_terminal_pair(self):
        self.call("register", self.service)
        for i, (state, outcome) in enumerate([("failed", "failed"), ("failed", "skipped"),
                                               ("failed", "error"), ("cancelled", "error")]):
            start = dict(self.running, id=str(i) * 32)
            self.call("start", start)
            terminal = dict(start, state=state, outcome=outcome, finished=FINISH, reason="synthetic")
            if outcome != "skipped":
                terminal["template_sha256"] = "b" * 64
            self.assertEqual(self.call("finish", terminal), terminal)

    def test_concurrent_finish_only_one_wins(self):
        self.call("register", self.service)
        self.call("start", self.running)
        def finish():
            result = subprocess.run([sys.executable, "-I", "-B", str(BRIDGE)], text=True,
                                     input=json.dumps({"db": str(self.db), "op": "finish", "data": self.passed}),
                                     capture_output=True, timeout=12)
            return result.returncode == 0
        with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
            self.assertEqual(sum(pool.map(lambda _: finish(), range(2))), 1)
        self.assertEqual(self.call("runs"), [self.passed])

    def test_migration_backup_restore(self):
        self.legacy(self.passed)
        self.assertEqual(self.call("runs"), [self.passed])
        backups = list(self.root.glob("forge-schema-v1-*.sqlite3"))
        self.assertEqual(len(backups), 1)
        with closing(sqlite3.connect(backups[0])) as old:
            self.assertEqual(old.execute("PRAGMA user_version").fetchone()[0], 1)
            self.assertEqual(json.loads(old.execute("SELECT payload FROM runs").fetchone()[0]), self.passed)
            restored = self.root / "restored.sqlite3"
            with closing(sqlite3.connect(restored)) as dest:
                old.backup(dest)
        self.assertEqual(self.call("runs", path=restored), [self.passed])
        self.assertEqual(self.call("runs"), [self.passed])

    def test_invalid_legacy_rolls_back_and_future_version_refused(self):
        bad = dict(self.passed, state="failed")
        self.legacy(bad)
        self.call("runs", ok=False)
        with closing(sqlite3.connect(self.db)) as db, db:
            self.assertEqual(db.execute("PRAGMA user_version").fetchone()[0], 1)
            self.assertEqual(json.loads(db.execute("SELECT payload FROM runs").fetchone()[0]), bad)
            self.assertIsNone(db.execute("SELECT name FROM sqlite_master WHERE name='runs_v2'").fetchone())
            db.execute("PRAGMA user_version=99")
        self.call("runs", ok=False)
        with closing(sqlite3.connect(self.db)) as db, db:
            self.assertEqual(db.execute("PRAGMA user_version").fetchone()[0], 99)

    def test_failure_after_ddl_rolls_back_migration(self):
        self.legacy(self.passed)
        migrate = runpy.run_path(str(BRIDGE))["migrate"]
        def fail(*args):
            raise RuntimeError("synthetic copy failure")
        with closing(sqlite3.connect(self.db)) as db:
            db.row_factory = sqlite3.Row
            db.execute("PRAGMA foreign_keys=ON")
            with patch.dict(migrate.__globals__, {"insert_run": fail}):
                with self.assertRaises(RuntimeError), db:
                    db.execute("BEGIN IMMEDIATE")
                    migrate(db, str(self.db))
            self.assertEqual(db.execute("PRAGMA user_version").fetchone()[0], 1)
            self.assertIsNone(db.execute("SELECT name FROM sqlite_master WHERE name='runs_v2'").fetchone())
            self.assertEqual(json.loads(db.execute("SELECT payload FROM runs").fetchone()[0]), self.passed)
        self.assertEqual(len(list(self.root.glob("forge-schema-v1-*.sqlite3"))), 1)

    def test_failed_operations_do_not_repeat_a_successful_migration(self):
        self.legacy(self.passed)
        for _ in range(3):
            self.call("run", {"id": "invalid"}, ok=False)
        self.call("unknown", ok=False)
        with closing(sqlite3.connect(self.db)) as db, db:
            self.assertEqual(db.execute("PRAGMA user_version").fetchone()[0], 2)
            self.assertEqual(json.loads(db.execute("SELECT payload FROM runs").fetchone()[0]), self.passed)
        self.assertEqual(len(list(self.root.glob("forge-schema-v1-*.sqlite3"))), 1)
        self.assertEqual(self.call("runs"), [self.passed])

    def test_contract_fixtures(self):
        validate = runpy.run_path(str(BRIDGE))["evidence"]
        fixtures = BRIDGE.parents[2] / "examples" / "contracts" / "evidence-v1"
        for path in sorted((fixtures / "valid").glob("*.json")):
            with self.subTest(path=path.name):
                validate(json.loads(path.read_text(encoding="utf-8")))
        for path in sorted((fixtures / "invalid").glob("*.json")):
            with self.subTest(path=path.name), self.assertRaises(ValueError):
                validate(json.loads(path.read_text(encoding="utf-8")))

    def test_contract_edge_cases_and_duplicate_keys(self):
        bridge = runpy.run_path(str(BRIDGE))
        repo = BRIDGE.parents[2]
        cases = json.loads((repo / "tests/contracts/testdata/edge-cases.json").read_text(encoding="utf-8"))
        checked = 0
        for case in cases:
            schema = case["schema"]
            if schema not in ("service-v1", "evidence-v1"):
                continue
            path = repo / "examples/contracts" / schema / "valid" / (case["base"] + ".json")
            data = json.loads(path.read_text(encoding="utf-8"))
            target = data
            for key in case["path"][:-1]:
                target = target[key]
            key = case["path"][-1]
            if case.get("remove"):
                del target[key]
            else:
                target[key] = case["set"]
            if schema == "service-v1":
                data["root"] = str(self.root)
            with self.subTest(schema=schema, reason=case["reason"]), self.assertRaises(ValueError):
                bridge["service" if schema == "service-v1" else "evidence"](data)
            checked += 1
        self.assertGreater(checked, 40)
        for raw in ('{"id":"a","id":"b"}', '{"metrics":{"requests":1,"requests":2}}',
                    '{"value":NaN}', '{} {}'):
            with self.subTest(raw=raw), self.assertRaises(ValueError):
                bridge["parse"](raw)

    def test_unverified_backup_is_not_advertised(self):
        self.legacy(self.passed)
        with closing(sqlite3.connect(self.db)) as db, db:
            db.execute("PRAGMA user_version=99")
        with self.assertRaises(ValueError):
            runpy.run_path(str(BRIDGE))["backup"](str(self.db))
        self.assertEqual(list(self.root.glob("forge-schema-v1-*.sqlite3")), [])
        self.assertEqual(len(list(self.root.glob("forge-schema-v1-*.sqlite3.partial"))), 1)

    def test_tampered_row_refused(self):
        self.call("register", self.service)
        self.call("start", self.running)
        with closing(sqlite3.connect(self.db)) as db, db:
            db.execute("UPDATE runs SET payload=?", (json.dumps(dict(self.running, service="other")),))
        self.call("runs", ok=False)


if __name__ == "__main__":
    unittest.main(verbosity=2)
