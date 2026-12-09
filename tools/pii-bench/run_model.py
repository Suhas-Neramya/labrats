#!/usr/bin/env python3
"""Run one model over data/test.jsonl on CPU and write preds/<name>__<mode>.jsonl.

    python run_model.py --kind tokcls --model Ramosh99/mixcode_pii_detector_v3 --mode int8

kind: tokcls | seqcls | gliner | gliner2.  mode: fp32 (torch) | int8 (ONNX Runtime, dynamic quantisation).
One process per model so RSS numbers are clean. Latency is per message, batch size 1, 4 threads.
"""
import argparse, json, os, re, statistics, sys, time
import psutil

GLINER_LABELS = ["person name", "address", "date of birth", "national identity card number", "phone number",
                 "passport number", "tax identification number", "bank account number", "exam index number",
                 "vehicle registration number"]


def rss():
    return psutil.Process().memory_info().rss / 2**20


def load_tokcls(model, mode, workdir):
    from transformers import AutoTokenizer, pipeline
    tok = AutoTokenizer.from_pretrained(model)
    if mode == "onnx32":
        from optimum.onnxruntime import ORTModelForTokenClassification
        m = ORTModelForTokenClassification.from_pretrained(model, export=True)
    elif mode in ("int8", "int8pc"):
        from optimum.onnxruntime import ORTModelForTokenClassification, ORTQuantizer
        from optimum.onnxruntime.configuration import AutoQuantizationConfig
        d = os.path.join(workdir, model.replace("/", "_") + ("_pc" if mode == "int8pc" else ""))
        if not os.path.exists(os.path.join(d, "q", "model_quantized.onnx")):
            m = ORTModelForTokenClassification.from_pretrained(model, export=True)
            m.save_pretrained(d + "/fp")
            q = ORTQuantizer.from_pretrained(m)
            cfg = AutoQuantizationConfig.arm64(is_static=False, per_channel=(mode == "int8pc")) if os.uname().machine == "aarch64" \
                else AutoQuantizationConfig.avx2(is_static=False, per_channel=(mode == "int8pc"))
            q.quantize(save_dir=d + "/q", quantization_config=cfg)
        m = ORTModelForTokenClassification.from_pretrained(d + "/q", file_name="model_quantized.onnx")
    else:
        from transformers import AutoModelForTokenClassification
        m = AutoModelForTokenClassification.from_pretrained(model).eval()
    pipe = pipeline("token-classification", model=m, tokenizer=tok, aggregation_strategy="simple", device=-1)

    def predict(text):
        out = []
        for e in pipe(text):
            s, t = e["start"], e["end"]
            while s < t and text[s].isspace():
                s += 1
            out.append({"start": s, "end": t, "label": e["entity_group"], "score": float(e["score"])})
        return out, None
    return predict


def load_seqcls(model, mode, workdir):
    import torch
    from transformers import AutoTokenizer, AutoModelForSequenceClassification
    tok = AutoTokenizer.from_pretrained(model)
    if mode == "onnx32":
        from optimum.onnxruntime import ORTModelForSequenceClassification
        m = ORTModelForSequenceClassification.from_pretrained(model, export=True)
        id2label = m.config.id2label
    elif mode in ("int8", "int8pc"):
        from optimum.onnxruntime import ORTModelForSequenceClassification, ORTQuantizer
        from optimum.onnxruntime.configuration import AutoQuantizationConfig
        d = os.path.join(workdir, model.replace("/", "_") + ("_pc" if mode == "int8pc" else ""))
        if not os.path.exists(os.path.join(d, "q", "model_quantized.onnx")):
            m = ORTModelForSequenceClassification.from_pretrained(model, export=True)
            q = ORTQuantizer.from_pretrained(m)
            cfg = AutoQuantizationConfig.arm64(is_static=False, per_channel=(mode == "int8pc")) if os.uname().machine == "aarch64" \
                else AutoQuantizationConfig.avx2(is_static=False, per_channel=(mode == "int8pc"))
            q.quantize(save_dir=d + "/q", quantization_config=cfg)
        m = ORTModelForSequenceClassification.from_pretrained(d + "/q", file_name="model_quantized.onnx")
        id2label = m.config.id2label
    else:
        m = AutoModelForSequenceClassification.from_pretrained(model).eval()
        id2label = m.config.id2label
    pos = [int(i) for i, l in id2label.items() if re.search(r"(^|_)(valid_pii|pii|yes|contains)", l.lower()) and "non" not in l.lower() and "no_" not in l.lower()]
    pos = pos[0] if pos else 1
    print("label map", id2label, "positive id", pos, file=sys.stderr)

    def predict(text):
        enc = tok(text, return_tensors="pt", truncation=True, max_length=256)
        with torch.no_grad():
            logits = m(**enc).logits[0]
        return [], float(torch.softmax(logits, -1)[pos])
    return predict


def load_gliner(model, mode, workdir):
    from gliner import GLiNER
    if mode == "int8":
        from huggingface_hub import list_repo_files
        files = list_repo_files(model)
        pick = next((f for f in files if f.endswith("model_quint8.onnx") or f.endswith("model_int8.onnx")), None) \
            or next((f for f in files if f.endswith("model.onnx")), None)
        if pick is None:
            raise SystemExit("no onnx in repo")
        print("onnx file", pick, file=sys.stderr)
        m = GLiNER.from_pretrained(model, load_onnx_model=True, onnx_model_file=pick)
    else:
        m = GLiNER.from_pretrained(model)

    def predict(text):
        ents = m.predict_entities(text, GLINER_LABELS, threshold=0.4)
        return [{"start": e["start"], "end": e["end"], "label": e["label"], "score": float(e["score"])} for e in ents], None
    return predict


def load_gliner2(model, mode, workdir):
    from gliner2 import GLiNER2
    m = GLiNER2.from_pretrained(model)

    def predict(text):
        res = m.extract_entities(text, GLINER_LABELS, include_spans=True, include_confidence=True)
        out = []
        for label, items in res["entities"].items():
            for it in items:
                out.append({"start": it["start"], "end": it["end"], "label": label, "score": float(it.get("confidence", 1.0))})
        return out, None
    return predict


def load_embedlr(model, mode, workdir):
    import joblib
    from sentence_transformers import SentenceTransformer
    enc = SentenceTransformer(model + "/st", device="cpu")
    clf = joblib.load(model + "/lr.joblib")

    def predict(text):
        return [], float(clf.predict_proba(enc.encode([text], show_progress_bar=False))[0, 1])
    return predict


LOADERS = {"embedlr": load_embedlr, "tokcls": load_tokcls, "seqcls": load_seqcls, "gliner": load_gliner, "gliner2": load_gliner2}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--kind", required=True)
    ap.add_argument("--model", required=True)
    ap.add_argument("--mode", default="fp32")
    ap.add_argument("--data", default="data/test.jsonl")
    ap.add_argument("--out", default="preds")
    ap.add_argument("--work", default="/tmp/onnx")
    ap.add_argument("--name", default=None)
    ap.add_argument("--export-only", action="store_true")
    ap.add_argument("--passes", type=int, default=1, help="repeat the whole set and keep each message's fastest time (host noise)")
    a = ap.parse_args()
    import torch
    torch.set_num_threads(4)
    base = rss()
    t0 = time.time()
    predict = LOADERS[a.kind](a.model, a.mode, a.work)
    load_s = time.time() - t0
    if a.export_only:
        return
    rows = [json.loads(l) for l in open(a.data, encoding="utf8")]
    for r in rows[:5]:
        predict(r["text"])
    after_load = rss()
    res, best = [], [float("inf")] * len(rows)
    for p in range(a.passes):
        for i, r in enumerate(rows):
            t = time.perf_counter()
            spans, score = predict(r["text"])
            ms = (time.perf_counter() - t) * 1000
            best[i] = min(best[i], ms)
            if p == 0:
                res.append({"id": r["id"], "spans": spans, "score": score})
    lat = list(best)
    for r, ms in zip(res, best):
        r["ms"] = ms
    lat.sort()
    meta = {"model": a.model, "kind": a.kind, "mode": a.mode, "p50_ms": statistics.median(lat),
            "p95_ms": lat[int(len(lat) * 0.95) - 1], "rss_mb": rss(), "rss_delta_mb": rss() - base,
            "rss_after_load_mb": after_load, "load_s": load_s, "n": len(rows)}
    os.makedirs(a.out, exist_ok=True)
    name = a.name or a.model.replace("/", "_")
    with open(f"{a.out}/{name}__{a.mode}.jsonl", "w", encoding="utf8") as f:
        f.write(json.dumps({"meta": meta}) + "\n")
        for r in res:
            f.write(json.dumps(r, ensure_ascii=False) + "\n")
    print(json.dumps(meta))


if __name__ == "__main__":
    main()
