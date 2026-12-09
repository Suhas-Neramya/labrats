#!/usr/bin/env python3
"""Local PII models behind a small internal HTTP API. Nothing here calls out; text never leaves the process.

  GET  /healthz   200 once both models are loaded and warm, 503 before
  POST /gate      {"text": "..."} -> {"score": 0.0-1.0}   how likely the text holds personal data
  POST /extract   {"text": "..."} -> {"spans": [{"start", "end", "label", "score"}]}  offsets in code points

The gate and the extractor are ONNX models built by `make pii-models` and read from PII_MODELS_DIR.
Long text is split into overlapping token windows, so a document gets the same treatment as a chat message.
The service has no authentication. It must only be reachable from the backend (compose network or localhost).
"""
import json
import logging
import os
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

import numpy as np

log = logging.getLogger("pii-sidecar")

MAX_TEXT_CHARS = int(os.environ.get("PII_MAX_TEXT_CHARS", "200000"))
MAX_BODY_BYTES = MAX_TEXT_CHARS * 6 + 1024  # worst case: every character escaped as \uXXXX
GATE_WINDOW, GATE_STRIDE = 62, 46         # the gate was trained on 64-token inputs
EXTRACT_WINDOW, EXTRACT_STRIDE = 254, 190
BATCH = 8


def make_windows(n, size, stride):
    """Start and end of each window over n tokens; consecutive windows overlap, the last one reaches n."""
    if n <= size:
        return [(0, n)]
    out, start = [], 0
    while True:
        end = min(start + size, n)
        out.append((start, end))
        if end == n:
            return out
        start += stride


def softmax(x):
    e = np.exp(x - x.max(axis=-1, keepdims=True))
    return e / e.sum(axis=-1, keepdims=True)


def group_entities(tags, scores, offsets, text):
    """Join B-/I- tagged tokens into spans (Hugging Face 'simple' aggregation), trimmed of whitespace."""
    spans, cur = [], None

    def close():
        nonlocal cur
        if cur:
            s, e = cur["start"], cur["end"]
            while s < e and text[s].isspace():
                s += 1
            while e > s and text[e - 1].isspace():
                e -= 1
            if e > s:
                spans.append({"start": s, "end": e, "label": cur["label"], "score": float(np.mean(cur["scores"]))})
        cur = None

    for tag, sc, (s, e) in zip(tags, scores, offsets):
        if tag == "O":
            close()
            continue
        prefix, _, label = tag.partition("-")
        if cur and prefix == "I" and cur["label"] == label:
            cur["end"] = e
            cur["scores"].append(sc)
        else:
            close()
            cur = {"start": s, "end": e, "label": label, "scores": [sc]}
    close()
    return spans


def merge_spans(spans):
    """Union overlapping spans of the same label (windows overlap), keeping the best score."""
    out = []
    for s in sorted(spans, key=lambda s: (s["label"], s["start"])):
        if out and out[-1]["label"] == s["label"] and s["start"] <= out[-1]["end"]:
            out[-1]["end"] = max(out[-1]["end"], s["end"])
            out[-1]["score"] = max(out[-1]["score"], s["score"])
        else:
            out.append(dict(s))
    return sorted(out, key=lambda s: (s["start"], s["end"]))


class Encoder:
    """A tokenizer plus an ONNX session; runs batches of token windows."""

    def __init__(self, directory: Path, threads: int):
        import onnxruntime as ort
        from tokenizers import Tokenizer

        self.meta = json.loads((directory / "meta.json").read_text())
        self.tok = Tokenizer.from_file(str(directory / "tokenizer.json"))
        self.tok.no_truncation()
        self.tok.no_padding()
        self.cls, self.sep, self.pad = (self.tok.token_to_id(t) for t in ("<s>", "</s>", "<pad>"))
        opts = ort.SessionOptions()
        opts.intra_op_num_threads = threads
        self.session = ort.InferenceSession(str(directory / "model.onnx"), opts, providers=["CPUExecutionProvider"])
        self.inputs = {i.name for i in self.session.get_inputs()}
        self.lock = threading.Semaphore(int(os.environ.get("PII_CONCURRENCY", "2")))

    def content(self, text):
        enc = self.tok.encode(text)
        keep = [i for i, m in enumerate(enc.special_tokens_mask) if not m]
        return [enc.ids[i] for i in keep], [enc.offsets[i] for i in keep]

    def run(self, windows):
        """windows: lists of token ids without specials. Returns the logits of each, specials stripped."""
        out = []
        for i in range(0, len(windows), BATCH):
            batch = windows[i:i + BATCH]
            width = max(len(w) for w in batch) + 2
            ids = np.full((len(batch), width), self.pad, dtype=np.int64)
            mask = np.zeros((len(batch), width), dtype=np.int64)
            for r, w in enumerate(batch):
                row = [self.cls, *w, self.sep]
                ids[r, :len(row)] = row
                mask[r, :len(row)] = 1
            feed = {"input_ids": ids, "attention_mask": mask}
            if "token_type_ids" in self.inputs:
                feed["token_type_ids"] = np.zeros_like(ids)
            with self.lock:
                logits = self.session.run(None, feed)[0]
            for r, w in enumerate(batch):
                out.append(logits[r] if logits.ndim == 2 else logits[r, 1:1 + len(w)])
        return out


class Gate:
    def __init__(self, directory: Path, threads: int):
        self.enc = Encoder(directory, threads)
        self.positive = int(self.enc.meta.get("positive_index", 1))

    def score(self, text):
        ids, _ = self.enc.content(text)
        wins = [ids[a:b] for a, b in make_windows(len(ids), GATE_WINDOW, GATE_STRIDE)]
        probs = [softmax(l)[self.positive] for l in self.enc.run(wins)]
        return float(max(probs))


class Extractor:
    def __init__(self, directory: Path, threads: int):
        self.enc = Encoder(directory, threads)
        self.labels = {int(k): v for k, v in self.enc.meta["id2label"].items()}

    def extract(self, text):
        ids, offsets = self.enc.content(text)
        spans = []
        wins = make_windows(len(ids), EXTRACT_WINDOW, EXTRACT_STRIDE)
        for (a, b), logits in zip(wins, self.enc.run([ids[a:b] for a, b in wins])):
            probs = softmax(logits)
            best = probs.argmax(axis=-1)
            tags = [self.labels[int(i)] for i in best]
            spans += group_entities(tags, [float(probs[r, best[r]]) for r in range(len(best))], offsets[a:b], text)
        return merge_spans(spans)


class State:
    gate = None
    extractor = None
    error = None


def load(models: Path):
    threads = int(os.environ.get("PII_THREADS", str(min(4, os.cpu_count() or 2))))
    try:
        State.gate = Gate(models / "gate", threads)
        State.extractor = Extractor(models / "extractor", threads)
        # Warm both sessions so the first user message does not pay for graph setup.
        State.gate.score("My NIC is 912345678V")
        State.extractor.extract("Nimal Perera lives at 12 Temple Road, Kandy")
        log.info("models ready")
    except Exception as exc:  # noqa: BLE001 - reported through /healthz, requests fail closed
        State.error = f"{type(exc).__name__}: {exc}"
        log.error("models failed to load: %s", State.error)


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    wbufsize = 1 << 16  # send headers and body in one packet; separate writes cost 40 ms of delayed ACK

    def log_message(self, fmt, *args):  # never log request bodies or text
        pass

    def reply(self, code, body):
        data = json.dumps(body).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def ready(self):
        return State.gate is not None and State.extractor is not None

    def do_GET(self):
        if self.path != "/healthz":
            return self.reply(404, {"error": "not found"})
        if self.ready():
            return self.reply(200, {"status": "ok"})
        return self.reply(503, {"status": "loading" if State.error is None else "failed"})

    def do_POST(self):
        t0 = time.perf_counter()
        route = self.path
        if route not in ("/gate", "/extract"):
            return self.reply(404, {"error": "not found"})
        if not self.ready():
            return self.reply(503, {"error": "models not ready"})
        try:
            length = int(self.headers.get("Content-Length", "-1"))
            if length < 0 or length > MAX_BODY_BYTES:
                return self.reply(413, {"error": "body too large"})
            text = json.loads(self.rfile.read(length))["text"]
            if not isinstance(text, str):
                raise ValueError("text must be a string")
        except (ValueError, KeyError, TypeError):
            return self.reply(400, {"error": "expected {\"text\": string}"})
        if len(text) > MAX_TEXT_CHARS:
            return self.reply(413, {"error": "text too long"})
        try:
            body = {"score": State.gate.score(text)} if route == "/gate" else {"spans": State.extractor.extract(text)}
        except Exception as exc:  # noqa: BLE001
            log.error("inference failed: %s", type(exc).__name__)
            return self.reply(500, {"error": "inference failed"})
        log.info("%s ok chars=%d ms=%.1f", route, len(text), (time.perf_counter() - t0) * 1000)
        self.reply(200, body)


def main():
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(name)s %(message)s")
    addr = os.environ.get("PII_ADDR", "0.0.0.0:8090")
    host, _, port = addr.rpartition(":")
    threading.Thread(target=load, args=(Path(os.environ.get("PII_MODELS_DIR", "/models")),), daemon=True).start()
    ThreadingHTTPServer((host, int(port)), Handler).serve_forever()


if __name__ == "__main__":
    main()
