"""sample-http@1: run the approved sample fixture and answer with contract v1.

Reads one forge.adapter-request/v1 object from stdin and writes one
forge.adapter-response/v1 object to stdout. Forge places app.py and
test_app.py, both compiled into the binary, in the working directory.
"""
import contextlib
import io
import json
import sys
import types


def load(name, path):
    with open(path, encoding="utf-8") as source:
        code = compile(source.read(), path, "exec")
    module = types.ModuleType(name)
    sys.modules[name] = module
    exec(code, module.__dict__)
    return module


def verify():
    load("app", "app.py")
    measured = load("fixture", "test_app.py").verify()
    return {
        "requests": {"value": measured["requests"], "unit": "count"},
        "p95_ms": {"value": measured["p95_ms"], "unit": "ms"},
        "requests_per_second": {"value": measured["requests_per_second"], "unit": "requests_per_second"},
    }


request = json.load(sys.stdin)
response = {
    "schemaVersion": "forge.adapter-response/v1",
    "runId": request["runId"],
    "adapter": request["adapter"],
}
try:
    if (request["schemaVersion"], request["adapter"], request["operation"]) != (
        "forge.adapter-request/v1", "sample-http@1", "verify"):
        raise ValueError("unsupported request")
    # Output of the code under test is not part of the contract.
    with contextlib.redirect_stdout(io.StringIO()):
        response.update(outcome="passed", measurements=verify())
except AssertionError:
    response.update(outcome="failed", reasonCode="assertion_failed")
except Exception:
    response.update(outcome="error", reasonCode="adapter_error")
print(json.dumps(response, allow_nan=False))
