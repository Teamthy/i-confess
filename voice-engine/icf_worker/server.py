"""GPU worker HTTP server implementing the voice-engine wire protocol.

    GET  /v1/health        -> 200 {"status":"ok"} | 503
    GET  /v1/capabilities  -> capabilities JSON
    POST /v1/synthesize    <- GenerateRequest JSON -> mastered audio/wav
    POST /v1/synthesize/stream <- GenerateRequest -> streamed audio/wav (unknown length)
    POST /v1/clone         <- CloneRequest JSON  -> {"speaker_handle": ...}
    POST /v1/ingest        <- IngestRequest -> segments + report (see ingest.py)
    GET  /v1/ingest/{recording_id}/progress -> live stage and fraction of a digestion on this worker
    POST /v1/train         <- TrainRequest  -> 202          (see train.py)
    GET  /v1/train/{id}    -> run status
    POST /v1/train/{id}/cancel

The Go API never performs inference: it enqueues a job, and its queue worker
calls this server. Only the Go side authorizes rights; this process trusts a
shared bearer token (ICF_WORKER_TOKEN) and must not be exposed publicly.

Run:  python -m icf_worker.server --engine cosyvoice --port 8601
"""

from __future__ import annotations

import argparse
import hashlib
import hmac
import json
import logging
import os
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import numpy as np

import math
import re
import struct

from . import ingest as ingest_mod
import base64

from . import dsp, encode as encode_mod, mastering, wav
from .engines import Engine, EngineError, load_engine, resolve_checkpoint
from .storage import StorageError
from .train import TrainingError, TrainingManager

log = logging.getLogger("icf_worker")
MAX_BODY = 2 << 20
# /v1/encode carries a whole WAV master (base64): allow up to ~160 MB.
ENCODE_MAX_BODY = int(os.environ.get("ICF_ENCODE_MAX_BODY", str(160 << 20)))


def render(engine: Engine, req: dict) -> tuple[bytes, dict]:
    t_all = time.perf_counter()  # checkpoint/weight preparation occupies the worker too
    chunks = req.get("chunks") or []
    if not chunks:
        raise EngineError("content", "no chunks to synthesize")
    checkpoint = resolve_checkpoint(req.get("checkpoint_uri", ""))
    engine.prepare_render(checkpoint)
    params = dict(req.get("params") or {})
    rate = engine.sample_rate
    parts: list[np.ndarray] = []
    # Two clocks, because they answer two different questions (audit VE-017).
    # `inference_seconds` is the time spent inside the model - the number a
    # GPU-hour bill multiplies. `worker_seconds` is the whole request, model
    # plus mastering plus WAV encoding, which is what a capacity planner needs
    # to know how much of one worker's hour a render occupies. Reporting only
    # the first would silently under-report a request that spent 40 s in a
    # limiter and 2 s in the model; reporting only the second would price CPU
    # mastering as if it were an A100.
    infer_s = 0.0
    for c in chunks:
        text = (c.get("text") or "").strip()
        if text:
            t0 = time.perf_counter()
            audio = engine.synthesize_chunk(text, reference=req.get("reference"), checkpoint=checkpoint,
                                            params=params, chunk=c)
            infer_s += time.perf_counter() - t0
            rate = engine.sample_rate
            parts.append(np.asarray(audio, dtype=np.float64))
        pause = int(c.get("silence_after_ms") or 0)
        if pause > 0:
            parts.append(np.zeros(int(rate * min(pause, 5000) / 1000)))
    x = np.concatenate(parts) if parts else np.zeros(0)
    if x.size == 0:
        raise EngineError("model", "engine produced no audio")
    y, chain = dsp.process(x, rate)
    rep = chain.master
    body = wav.encode(y, rate)
    worker_s = time.perf_counter() - t_all
    headers = {
        "Content-Type": "audio/wav",
        "X-Sample-Rate": str(rate),
        "X-Duration-Ms": str(int(1000 * y.size / rate)),
        "X-Engine": engine.wire_name,
        "X-Engine-Version": engine.version,
        "X-Loudness-LUFS": f"{rep.output_lufs:.2f}",
        "X-True-Peak-dBTP": f"{rep.output_true_peak_dbtp:.2f}",
        "X-Peak-Limited": "1" if rep.peak_limited else "0",
        "X-DSP-Chain": ",".join(chain.stages),
        "X-Limiter-Max-dB": f"{chain.limiter_max_db:.2f}",
        "X-Trimmed-Ms": f"{chain.trimmed_ms:.0f}",
        # Cost telemetry (audit VE-017). The Go API stores both numbers on the
        # generation, and the batch budget is derived from the measured
        # inference seconds rather than from a guess.
        "X-Inference-Seconds": f"{infer_s:.3f}",
        "X-Worker-Seconds": f"{worker_s:.3f}",
        # Provenance travels with the bytes (Go also writes it to the DB).
        "X-Synthetic": "true",
        "X-Audio-SHA256": hashlib.sha256(body).hexdigest(),
    }
    return body, headers


def _stream_header(rate: int) -> bytes:
    """WAV header with 0xFFFFFFFF sizes: 'length unknown', which players accept."""
    return (b"RIFF" + struct.pack("<I", 0xFFFFFFFF) + b"WAVEfmt " + struct.pack("<IHHIIHH", 16, 1, 1, rate, rate * 2, 2, 16)
            + b"data" + struct.pack("<I", 0xFFFFFFFF))


def render_stream(engine: Engine, req: dict):
    """Yield WAV bytes chunk by chunk.

    Whole-file loudness mastering is impossible before the audio exists, so
    the gain is set from the first chunk's loudness (clamped to +/-20 dB), and
    each chunk is scaled down if its sample peak would exceed the ceiling. The
    cached, queued render remains the canonical mastered asset.

    Deliberately unmetered: a stream cannot report a total it has not spent
    yet, and HTTP trailers are not reliably readable through every proxy in the
    chain. Live preview is therefore the one synthesis path with no cost
    header, and the README says so rather than implying the accounting is
    complete.
    """
    chunks = req.get("chunks") or []
    if not chunks:
        raise EngineError("content", "no chunks to synthesize")
    checkpoint = resolve_checkpoint(req.get("checkpoint_uri", ""))
    engine.prepare_render(checkpoint)
    params = dict(req.get("params") or {})
    target, ceiling = mastering.config_from_env()
    ceiling_lin = 10 ** (ceiling / 20)
    gain, header_sent = None, False
    for c in chunks:
        text = (c.get("text") or "").strip()
        parts = []
        if text:
            parts.append(np.asarray(engine.synthesize_chunk(text, reference=req.get("reference"), checkpoint=checkpoint,
                                                            params=params, chunk=c), dtype=np.float64))
        rate = engine.sample_rate
        pause = int(c.get("silence_after_ms") or 0)
        if pause > 0:
            parts.append(np.zeros(int(rate * min(pause, 5000) / 1000)))
        if not parts:
            continue
        x = np.concatenate(parts)
        if gain is None and text:
            lin = mastering.integrated_loudness(x, rate)
            gain = 0.0 if not math.isfinite(lin) else float(np.clip(target - lin, -20, 20))
        y = x * (10 ** ((gain or 0.0) / 20))
        peak = float(np.max(np.abs(y))) if y.size else 0.0
        if peak > ceiling_lin:
            y *= ceiling_lin / peak
        if not header_sent:
            yield _stream_header(rate)
            header_sent = True
        yield (np.clip(y, -1, 1) * 32767).astype("<i2").tobytes()


TRAIN_PATH = re.compile(r"^/v1/train/([A-Za-z0-9_-]{1,80})(/cancel)?$")
INGEST_PROGRESS_PATH = re.compile(r"^/v1/ingest/([A-Za-z0-9_-]{1,80})/progress$")


def make_handler(engine: Engine, token: str, trainer: TrainingManager | None = None):
    trainer = trainer or TrainingManager()
    # Each worker process has one engine, with mutable weights/sample rate.
    # Do not queue request threads on it: the Go job queue owns the backlog.
    synthesis_slot = threading.Lock()
    # Hash the mounted bundle once before listening, not per request or after
    # a response has been sent. The engine loader uses this same immutable root.
    identity = {"engine": engine.wire_name, "revision": engine.version}

    class Handler(BaseHTTPRequestHandler):
        server_version = "icf-voice-worker/1"

        def log_message(self, fmt, *args):  # route through logging, never log bodies
            log.info("%s %s", self.address_string(), fmt % args)

        def _json(self, code: int, obj: dict, headers: dict | None = None):
            b = json.dumps(obj).encode()
            self.send_response(code)
            for k, v in (headers or {}).items():
                self.send_header(k, v)
            self.send_header("Content-Type", "application/json")
            self.send_header("Cache-Control", "no-store")
            self.send_header("Content-Length", str(len(b)))
            self.end_headers()
            self.wfile.write(b)

        def _err(self, code: int, cls: str, msg: str, headers: dict | None = None):
            self._json(code, {"error": {"class": cls, "message": msg}}, headers)

        def _authorized(self) -> bool:
            if not token:
                return True  # dev only; main() refuses this in production
            got = self.headers.get("Authorization", "")
            return hmac.compare_digest(got.encode(), f"Bearer {token}".encode())

        def do_GET(self):
            if not self._authorized():
                return self._err(401, "permanent", "unauthorized")
            if self.path == "/v1/health":
                ok = engine.healthy()
                return self._json(200 if ok else 503, {"status": "ok" if ok else "unavailable"})
            m = INGEST_PROGRESS_PATH.match(self.path)
            if m:
                p = ingest_mod.get_progress(m.group(1))
                if not p:
                    return self._err(404, "permanent", "no digestion in progress for this recording on this worker")
                p.pop("updated_at", None)
                return self._json(200, p)
            m = TRAIN_PATH.match(self.path)
            if m and not m.group(2):
                run = trainer.get(m.group(1))
                if not run:
                    return self._err(404, "permanent", "unknown run")
                return self._json(200, run.view())
            if self.path == "/v1/capabilities":
                caps = dict(engine.capabilities, **engine.runtime_capabilities(),
                            engine=identity["engine"], engine_version=identity["revision"])
                # /v1/synthesize/stream works for every engine: it emits audio
                # chunk by chunk even when the engine itself can't stream inside
                # a chunk. The granularity tells callers which of the two they get.
                caps["streaming_granularity"] = "native" if caps.get("streaming") else "chunk"
                caps["streaming"] = True
                return self._json(200, caps)
            self._err(404, "permanent", "not found")

        def _synthesize(self, req):
            if not isinstance(req, dict) or req.get("expected_worker") != identity:
                return self._err(409, "identity", "worker engine or checkpoint does not match the request")
            if not synthesis_slot.acquire(blocking=False):
                # Retry-After marks this as capacity, not a fault: the API
                # waits and retries instead of opening its circuit breaker or
                # substituting a fallback engine for a voice that is only busy.
                return self._err(503, "transient", "synthesis worker busy", {"Retry-After": "1"})
            try:
                if self.path == "/v1/synthesize/stream":
                    return self._stream(req)  # hold the slot across all chunks
                body, headers = render(engine, req)
            finally:
                synthesis_slot.release()

            # The master is already rendered. A slow download need not hold the GPU.
            self.send_response(200)
            for k, v in headers.items():
                self.send_header(k, v)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def _stream(self, req):
            gen = render_stream(engine, req)
            first = next(gen, None)  # surface engine errors before headers
            if first is None:
                return self._err(422, "content", "nothing to synthesize")
            self.close_connection = True
            # Bound stalled socket writes, not inference time or total stream length.
            self.connection.settimeout(30)
            self.send_response(200)
            self.send_header("Content-Type", "audio/wav")
            self.send_header("X-Engine", engine.wire_name)
            self.send_header("X-Engine-Version", engine.version)
            self.send_header("X-Sample-Rate", str(engine.sample_rate))
            self.send_header("X-Synthetic", "true")
            self.send_header("Cache-Control", "no-store")
            self.end_headers()
            try:
                self.wfile.write(first)
                for b in gen:
                    self.wfile.write(b)
                    self.wfile.flush()
            except (BrokenPipeError, ConnectionResetError, TimeoutError):
                log.info("stream connection lost; stopping synthesis")
            except Exception as exc:  # headers sent; never append a JSON error to the WAV
                log.warning("stream aborted after audio started: %s", type(exc).__name__)
            finally:
                gen.close()

        def do_POST(self):
            if not self._authorized():
                return self._err(401, "permanent", "unauthorized")
            n = int(self.headers.get("Content-Length") or 0)
            limit = ENCODE_MAX_BODY if self.path == "/v1/encode" else MAX_BODY
            if n <= 0 or n > limit:
                return self._err(413, "content", "request body missing or too large")
            try:
                req = json.loads(self.rfile.read(n))
            except ValueError:
                return self._err(400, "content", "invalid JSON")
            try:
                if self.path in ("/v1/synthesize", "/v1/synthesize/stream"):
                    return self._synthesize(req)
                if self.path == "/v1/ingest":
                    for k in ("audio_key", "segment_prefix"):
                        if not req.get(k):
                            return self._err(400, "permanent", f"{k} is required")
                    res = ingest_mod.ingest(req)
                    return self._json(200, {"duration_ms": res.duration_ms, "segments": res.segments,
                                            "report": res.report})
                if self.path == "/v1/encode":
                    formats = req.get("formats") or ["aac", "opus", "mp3"]
                    if req.get("audio_b64"):
                        try:
                            master = base64.b64decode(req["audio_b64"], validate=True)
                        except ValueError:
                            return self._err(400, "permanent", "audio_b64 is not valid base64")
                        out = {}
                        for fmt, (data, ctype, ext) in encode_mod.encode_bytes(master, formats).items():
                            out[fmt] = {"b64": base64.b64encode(data).decode(), "sha256": hashlib.sha256(data).hexdigest(),
                                        "bytes": len(data), "content_type": ctype, "ext": ext}
                        return self._json(200, {"variants": out})
                    if req.get("key"):
                        return self._json(200, {"variants": encode_mod.encode(req["key"], formats)})
                    return self._err(400, "permanent", "send audio_b64 or key")
                if self.path == "/v1/train":
                    trainer.submit(req)
                    return self._json(202, {"run_id": req.get("run_id"), "status": "RUNNING"})
                m = TRAIN_PATH.match(self.path)
                if m and m.group(2):
                    ok = trainer.cancel(m.group(1))
                    return self._json(200 if ok else 404, {"cancelled": ok})
                if self.path == "/v1/clone":
                    ref = req.get("reference") or {}
                    resolve_checkpoint(ref.get("uri", ""))  # must exist locally
                    handle = hashlib.sha256(f"{req.get('voice_id')}|{ref.get('id')}".encode()).hexdigest()[:24]
                    return self._json(200, {"speaker_handle": handle})
                self._err(404, "permanent", "not found")
            except TrainingError as e:
                code = {"content": 422, "permanent": 400, "model": 503}.get(e.cls, 500)
                self._err(code, e.cls, str(e))
            except StorageError as e:
                self._err(404, "storage", str(e))
            except ValueError as e:
                self._err(422, "content", str(e))
            except EngineError as e:
                code = {"content": 422, "permanent": 400, "model": 503, "gpu": 503, "identity": 409}.get(e.cls, 500)
                self._err(code, e.cls, str(e))
            except MemoryError:
                self._err(503, "gpu", "out of memory")
            except Exception:  # noqa: BLE001 - classify, never leak a traceback
                log.exception("synthesis failed")
                self._err(500, "transient", "internal worker error")

    return Handler


def main(argv=None):
    ap = argparse.ArgumentParser()
    ap.add_argument("--engine", default=os.environ.get("ICF_ENGINE", "cosyvoice"))
    ap.add_argument("--host", default=os.environ.get("ICF_WORKER_HOST", "0.0.0.0"))
    ap.add_argument("--port", type=int, default=int(os.environ.get("ICF_WORKER_PORT", "8601")))
    args = ap.parse_args(argv)
    logging.basicConfig(level=logging.INFO)
    token = os.environ.get("ICF_WORKER_TOKEN", "")
    if not token and os.environ.get("ICF_ENV") == "production":
        raise SystemExit("ICF_WORKER_TOKEN is required in production")
    engine = load_engine(args.engine)
    srv = ThreadingHTTPServer((args.host, args.port), make_handler(engine, token, TrainingManager()))
    log.info("voice worker %s listening on %s:%d", engine.name, args.host, args.port)
    srv.serve_forever()


if __name__ == "__main__":
    main()
