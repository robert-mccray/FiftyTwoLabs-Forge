"""Fixed SQLite transport for Forge; only known operations and v1 payloads."""
import datetime
import json
import math
import os
import pathlib
import re
import sqlite3
import sys
import tempfile

SCHEMA = 2
READS = {"services", "service", "runs", "run"}
PAIRS = {("running", "pending"), ("succeeded", "passed"),
         ("failed", "failed"), ("failed", "skipped"), ("failed", "error"),
         ("cancelled", "error")}
BASE = {"schemaVersion", "id", "service", "adapter", "started", "state", "outcome", "scope"}
IDENTITY = {"schemaVersion", "id", "service", "adapter", "started", "scope"}


def require(condition):
    if not condition:
        raise ValueError("invalid storage record or transition")


def unique_object(items):
    result = {}
    for key, value in items:
        require(key not in result)
        result[key] = value
    return result


def parse(raw):
    return json.loads(raw, object_pairs_hook=unique_object,
                      parse_constant=lambda _: require(False))


def dump(data):
    return json.dumps(data, allow_nan=False)


def matches(value, pattern):
    return isinstance(value, str) and re.fullmatch(pattern, value) is not None


def identifier(value):
    return matches(value, r"[a-z][a-z0-9-]{0,62}")


def run_id(value):
    return matches(value, r"[0-9a-f]{32}")


def timestamp(value):
    require(matches(value, r"[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}\.[0-9]{9}Z"))
    # Validate real UTC dates; compare original fixed-width values for nanoseconds.
    datetime.datetime.strptime(value[:19], "%Y-%m-%dT%H:%M:%S")


def text(value, limit):
    return isinstance(value, str) and 0 < len(value) <= limit


def service(data):
    require(isinstance(data, dict) and set(data) == {
        "schemaVersion", "name", "owner", "template", "adapters", "environment", "root"})
    require(data["schemaVersion"] == "forge.service/v1" and identifier(data["name"])
            and identifier(data["owner"]) and data["template"] == "sample-http-service@1"
            and data["adapters"] == ["sample-http@1"] and data["environment"] == "local")
    require(isinstance(data["root"], str) and os.path.isabs(data["root"]) and "\x00" not in data["root"])
    return data


def evidence(data):
    require(isinstance(data, dict) and BASE <= set(data))
    require(data["schemaVersion"] == "forge.evidence/v1" and run_id(data["id"])
            and identifier(data["service"]) and data["adapter"] == "sample-http@1"
            and text(data["scope"], 512))
    pair = (data["state"], data["outcome"])
    require(all(isinstance(v, str) for v in pair) and pair in PAIRS)
    timestamp(data["started"])
    expected = BASE.copy()
    if pair != ("running", "pending"):
        expected.add("finished")
        timestamp(data.get("finished"))
        require(data["finished"] >= data["started"])
        if data["outcome"] != "skipped":
            expected.add("template_sha256")
            require(matches(data.get("template_sha256"), r"[0-9a-f]{64}"))
        if data["outcome"] == "passed":
            expected.add("metrics")
            metrics = data.get("metrics")
            require(isinstance(metrics, dict) and set(metrics) == {
                "requests", "p95_ms", "requests_per_second"})
            require(type(metrics["requests"]) is int and metrics["requests"] > 0)
            for key in ("p95_ms", "requests_per_second"):
                value = metrics[key]
                require(type(value) in (int, float) and math.isfinite(value) and value > 0)
        else:
            expected.add("reason")
            require(text(data.get("reason"), 256))
    require(set(data) == expected)
    return data


def service_row(row):
    data = service(parse(row["payload"]))
    require(row["name"] == data["name"])
    return data


def run_row(row):
    data = evidence(parse(row["payload"]))
    require(all(row[k] == data[k] for k in ("id", "service", "started", "state")))
    if "outcome" in row.keys():
        require(row["outcome"] == data["outcome"])
    return data


def create_runs(db, name):
    # Only these two internal identifiers are allowed; never interpolate input.
    require(name in ("runs", "runs_v2"))
    db.execute(f"""CREATE TABLE {name} (
        id TEXT PRIMARY KEY NOT NULL, service TEXT NOT NULL REFERENCES services(name),
        started TEXT NOT NULL, state TEXT NOT NULL, outcome TEXT NOT NULL,
        payload TEXT NOT NULL,
        CHECK ((state='running' AND outcome='pending') OR
               (state='succeeded' AND outcome='passed') OR
               (state='failed' AND outcome IN ('failed','skipped','error')) OR
               (state='cancelled' AND outcome='error')))""")


def insert_run(db, name, data):
    require(name in ("runs", "runs_v2"))
    db.execute(f"INSERT INTO {name} (id,service,started,state,outcome,payload) VALUES (?,?,?,?,?,?)",
               (data["id"], data["service"], data["started"], data["state"], data["outcome"], dump(data)))


def backup(path):
    # BEGIN IMMEDIATE on the writer prevents concurrent changes; a separate
    # reader can still take a consistent SQLite online backup (including WAL).
    fd, partial = tempfile.mkstemp(prefix="forge-schema-v1-", suffix=".sqlite3.partial",
                                   dir=os.path.dirname(os.path.abspath(path)))
    os.close(fd)
    target = partial.removesuffix(".partial")
    source = sqlite3.connect(path, timeout=5)
    try:
        dest = sqlite3.connect(partial, timeout=5)
        try:
            source.backup(dest)
            require(dest.execute("PRAGMA integrity_check").fetchone()[0] == "ok")
            require(dest.execute("PRAGMA user_version").fetchone()[0] == 1)
        finally:
            dest.close()
    finally:
        source.close()
    # Never advertise an interrupted or unverified backup as restorable.
    require(not os.path.exists(target))
    os.rename(partial, target)


def migrate(db, path):
    version = db.execute("PRAGMA user_version").fetchone()[0]
    if version == 0:
        db.execute("CREATE TABLE services (name TEXT PRIMARY KEY NOT NULL, payload TEXT NOT NULL)")
        create_runs(db, "runs")
    elif version == 1:
        # Fail closed on corrupt legacy records; originals remain unchanged.
        for row in db.execute("SELECT * FROM services"):
            service_row(row)
        require(not db.execute("PRAGMA foreign_key_check").fetchone())
        for row in db.execute("SELECT * FROM runs"):
            run_row(row)
        backup(path)
        create_runs(db, "runs_v2")
        for row in db.execute("SELECT * FROM runs"):
            insert_run(db, "runs_v2", run_row(row))
        db.execute("DROP TABLE runs")
        db.execute("ALTER TABLE runs_v2 RENAME TO runs")
    elif version == SCHEMA:
        return
    else:
        raise ValueError("unsupported database schema")
    db.execute("CREATE INDEX runs_service_started ON runs(service, started DESC)")
    db.execute("PRAGMA user_version=2")


def operate(db, op, data):
    if op == "doctor":
        return {"sqlite": sqlite3.sqlite_version, "schema": SCHEMA, "python": sys.version.split()[0]}
    if op == "register":
        service(data)
        db.execute("INSERT INTO services VALUES (?,?)", (data["name"], dump(data)))
        return data
    if op == "services":
        return [service_row(row) for row in db.execute("SELECT * FROM services ORDER BY name")]
    if op == "service":
        require(set(data) == {"name"} and identifier(data["name"]))
        row = db.execute("SELECT * FROM services WHERE name=?", (data["name"],)).fetchone()
        return service_row(row) if row else None
    if op == "start":
        evidence(data)
        require(data["state"] == "running")
        insert_run(db, "runs", data)
        return data
    if op == "finish":
        evidence(data)
        require(data["state"] != "running")
        row = db.execute("SELECT * FROM runs WHERE id=?", (data["id"],)).fetchone()
        require(row is not None)
        previous = run_row(row)
        require(previous["state"] == "running" and all(previous[k] == data[k] for k in IDENTITY))
        changed = db.execute("UPDATE runs SET state=?, outcome=?, payload=? WHERE id=? AND state='running'",
                             (data["state"], data["outcome"], dump(data), data["id"]))
        require(changed.rowcount == 1)
        return data
    if op == "runs":
        return [run_row(row) for row in db.execute(
            "SELECT * FROM runs ORDER BY started DESC, id DESC LIMIT 1000")]
    if op == "run":
        require(set(data) == {"id"} and run_id(data["id"]))
        row = db.execute("SELECT * FROM runs WHERE id=?", (data["id"],)).fetchone()
        return run_row(row) if row else None
    raise ValueError("unknown storage operation")


def read_only(path, op, data):
    """Runs a read operation without creating, migrating or changing the database."""
    require(op in READS)
    db = sqlite3.connect(pathlib.Path(path).as_uri() + "?mode=ro", timeout=5, uri=True)
    db.row_factory = sqlite3.Row
    try:
        db.execute("PRAGMA query_only=ON")
        db.execute("BEGIN")  # the version and the rows come from one snapshot
        version = db.execute("PRAGMA user_version").fetchone()[0]
        # The caller explains an unsupported schema; its tables are not read.
        return {"schema": version, "result": operate(db, op, data) if version == SCHEMA else None}
    finally:
        db.close()


def main():
    request = parse(sys.stdin.read())
    path = request["db"]
    if request.get("readOnly"):
        print(dump(read_only(path, request["op"], request.get("data") or {})))
        return
    db = sqlite3.connect(path, timeout=5)
    db.row_factory = sqlite3.Row
    try:
        db.execute("PRAGMA foreign_keys=ON")
        db.execute("PRAGMA busy_timeout=5000")
        # Commit a successful schema upgrade independently of the requested
        # operation. A later rejected command must not create another backup.
        with db:
            db.execute("BEGIN IMMEDIATE")
            migrate(db, path)
        with db:
            db.execute("BEGIN IMMEDIATE")
            result = operate(db, request["op"], request.get("data") or {})
        print(dump(result))
    finally:
        db.close()


if __name__ == "__main__":
    main()
