"""TimesFM 2.5 forecast sidecar for Lantern.

POST /forecast {"series": [{"id": str, "context": [float], "horizon": int}]}
  -> {"model": str, "forecasts": [{"id": str, "median": [...], "q10": [...], "q90": [...]}]}
GET /healthz -> ok

Binds 127.0.0.1 only. Loads google/timesfm-2.5-200m-pytorch (Apache-2.0) once.
"""

import json
import os
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import numpy as np
import timesfm

MODEL_ID = "google/timesfm-2.5-200m-pytorch"
MAX_CONTEXT, MAX_HORIZON = 1024, 256

model = timesfm.TimesFM_2p5_200M_torch.from_pretrained(MODEL_ID)
model.compile(
    timesfm.ForecastConfig(
        max_context=MAX_CONTEXT,
        max_horizon=MAX_HORIZON,
        normalize_inputs=True,
        use_continuous_quantile_head=True,
        force_flip_invariance=True,
        infer_is_positive=False,
        fix_quantile_crossing=True,
    )
)


def forecast(series):
    out = []
    # One forward pass per horizon length (TimesFM batches same-horizon inputs).
    by_h = {}
    for s in series:
        h = int(s["horizon"])
        if h < 1 or h > MAX_HORIZON or len(s["context"]) < 8:
            raise ValueError(f"series {s['id']}: need horizon 1..{MAX_HORIZON} and >= 8 context points")
        by_h.setdefault(h, []).append(s)
    results = {}
    for h, group in by_h.items():
        inputs = [np.asarray(s["context"][-MAX_CONTEXT:], dtype=np.float32) for s in group]
        point, quant = model.forecast(horizon=h, inputs=inputs)
        # quantile channels: [mean, q10, q20, ..., q90]
        for i, s in enumerate(group):
            results[s["id"]] = {
                "id": s["id"],
                "median": point[i, :h].astype(float).tolist(),
                "q10": quant[i, :h, 1].astype(float).tolist(),
                "q90": quant[i, :h, 9].astype(float).tolist(),
            }
    for s in series:
        out.append(results[s["id"]])
    return out


class Handler(BaseHTTPRequestHandler):
    def _send(self, code, body, ctype="application/json"):
        data = body if isinstance(body, bytes) else json.dumps(body).encode()
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        if self.path == "/healthz":
            self._send(200, b"ok\n", "text/plain")
        else:
            self._send(404, {"error": "not found"})

    def do_POST(self):
        if self.path != "/forecast":
            self._send(404, {"error": "not found"})
            return
        try:
            n = int(self.headers.get("Content-Length", "0"))
            req = json.loads(self.rfile.read(n))
            self._send(200, {"model": MODEL_ID, "forecasts": forecast(req["series"])})
        except Exception as e:  # report, don't crash the sidecar
            self._send(400, {"error": str(e)})

    def log_message(self, *args):
        pass


if __name__ == "__main__":
    port = int(os.environ.get("TSFM_PORT", "8099"))
    print(f"tsfm: {MODEL_ID} on 127.0.0.1:{port}", file=sys.stderr, flush=True)
    ThreadingHTTPServer(("127.0.0.1", port), Handler).serve_forever()
