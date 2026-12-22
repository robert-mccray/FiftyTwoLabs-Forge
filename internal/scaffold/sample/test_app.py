"""Run a deterministic synthetic fixture against a loopback-only HTTP server."""
from app import Handler
from concurrent.futures import ThreadPoolExecutor
from http.server import HTTPServer
from threading import Thread
from urllib.request import urlopen
from urllib.error import HTTPError
import json
import time
import unittest


def verify():
    server = HTTPServer(("127.0.0.1", 0), Handler)
    thread = Thread(target=server.serve_forever, daemon=True)
    thread.start()
    base = f"http://127.0.0.1:{server.server_port}"
    try:
        def request(_):
            started = time.perf_counter()
            with urlopen(base + "/health", timeout=2) as response:
                assert response.status == 200
                assert json.load(response) == {"status": "ok"}
            return (time.perf_counter() - started) * 1000

        try:
            urlopen(base + "/missing", timeout=2).close()
            raise AssertionError("missing endpoint should return 404")
        except HTTPError as exc:
            assert exc.code == 404
            exc.close()

        started = time.perf_counter()
        with ThreadPoolExecutor(max_workers=4) as executor:
            elapsed = sorted(executor.map(request, range(20)))
        duration = time.perf_counter() - started
        return {"requests": len(elapsed), "p95_ms": round(elapsed[18], 3),
                "requests_per_second": round(len(elapsed) / duration, 3)}
    finally:
        server.shutdown()
        server.server_close()
        thread.join()


class TestHTTP(unittest.TestCase):
    def test_fixture(self):
        self.assertEqual(verify()["requests"], 20)


if __name__ == "__main__":
    unittest.main()
