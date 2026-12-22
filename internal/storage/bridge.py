"""Fixed SQLite transport for the Forge Go core; stdin/stdout JSON only."""
import json
import sqlite3
import sys

request = json.load(sys.stdin)
db = sqlite3.connect(request["db"], timeout=5)
db.row_factory = sqlite3.Row
db.execute("PRAGMA foreign_keys=ON")
db.execute("PRAGMA busy_timeout=5000")

with db:
    db.execute("BEGIN IMMEDIATE")
    version = db.execute("PRAGMA user_version").fetchone()[0]
    if version == 0:
        db.execute("CREATE TABLE services (name TEXT PRIMARY KEY, payload TEXT NOT NULL)")
        db.execute("""CREATE TABLE runs (
            id TEXT PRIMARY KEY, service TEXT NOT NULL REFERENCES services(name),
            started TEXT NOT NULL, state TEXT NOT NULL CHECK(state IN ('running','succeeded','failed','cancelled')),
            payload TEXT NOT NULL)""")
        db.execute("CREATE INDEX runs_service_started ON runs(service, started DESC)")
        db.execute("PRAGMA user_version=1")
    elif version != 1:
        raise ValueError("unsupported database schema")
    op = request["op"]
    data = request.get("data") or {}
    result = None
    if op == "doctor":
        result = {"sqlite": sqlite3.sqlite_version, "schema": 1, "python": sys.version.split()[0]}
    elif op == "register":
        db.execute("INSERT INTO services VALUES (?,?)", (data["name"], json.dumps(data)))
        result = data
    elif op == "services":
        result = [json.loads(row["payload"]) for row in db.execute("SELECT payload FROM services ORDER BY name")]
    elif op == "service":
        row = db.execute("SELECT payload FROM services WHERE name=?", (data["name"],)).fetchone()
        result = json.loads(row["payload"]) if row else None
    elif op == "start":
        db.execute("INSERT INTO runs VALUES (?,?,?,?,?)",
                   (data["id"], data["service"], data["started"], "running", json.dumps(data)))
        result = data
    elif op == "finish":
        changed = db.execute("UPDATE runs SET state=?, payload=? WHERE id=? AND service=? AND state='running'",
                             (data["state"], json.dumps(data), data["id"], data["service"]))
        if changed.rowcount != 1:
            raise ValueError("invalid run transition")
        result = data
    elif op == "runs":
        result = [json.loads(row["payload"]) for row in db.execute(
            "SELECT payload FROM runs ORDER BY started DESC, id DESC LIMIT 1000")]
    elif op == "run":
        row = db.execute("SELECT payload FROM runs WHERE id=?", (data["id"],)).fetchone()
        result = json.loads(row["payload"]) if row else None
    else:
        raise ValueError("unknown storage operation")
db.close()
print(json.dumps(result, allow_nan=False))
