"""Synthetic HTTP service. No external dependencies or data."""
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
import os


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        status, data = (200, {"status": "ok"}) if self.path == "/health" else (404, {"error": "not found"})
        body = json.dumps(data).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


if __name__ == "__main__":
    HTTPServer((os.environ.get("HOST", "127.0.0.1"), 8080), Handler).serve_forever()
