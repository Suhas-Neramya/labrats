#!/usr/bin/env python3
"""Build the two local PII models into /out (the repo's ./models). Runs inside tools/pii-models/Dockerfile.

  extractor/  Ramosh99/mixcode_pii_detector_v3 at a pinned revision, exported to ONNX (fp32 by default;
              EXTRACTOR_PRECISION=int8 quantises it, which costs PERSON recall, see research note 25)
  gate/       xlm-roberta-base fine-tuned on tools/pii-bench/data/train.jsonl (fixed seed), exported to int8 ONNX

Both directories hold model.onnx, tokenizer.json and meta.json. MANIFEST.json lists every file's sha256.
Existing outputs are kept unless FORCE=1.
"""
import hashlib, json, os, shutil, subprocess, sys
from pathlib import Path

REPO = Path(os.environ.get("REPO", "/repo"))
OUT = Path(os.environ.get("OUT", "/out"))
WORK = Path(os.environ.get("WORK", "/work/tmp"))
PINS = json.loads((REPO / "tools/pii-models/pins.json").read_text())
FORCE = os.environ.get("FORCE") == "1"
PRECISION = os.environ.get("EXTRACTOR_PRECISION", "fp32")


def sha256(p: Path) -> str:
    h = hashlib.sha256()
    with open(p, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def quantize(model_dir: Path, onnx_name: str, out_dir: Path, per_channel: bool):
    from optimum.onnxruntime import ORTQuantizer
    from optimum.onnxruntime.configuration import AutoQuantizationConfig
    # avx2 settings (u8 activations, reduced range) run on both x86 and arm64 ONNX Runtime builds.
    cfg = AutoQuantizationConfig.avx2(is_static=False, per_channel=per_channel)
    q = ORTQuantizer.from_pretrained(model_dir, file_name=onnx_name)
    q.quantize(save_dir=out_dir, quantization_config=cfg)


def finish(dst: Path, src_tok: Path, meta: dict):
    shutil.copy(src_tok / "tokenizer.json", dst / "tokenizer.json")
    (dst / "meta.json").write_text(json.dumps(meta, indent=2, sort_keys=True) + "\n")


def build_extractor():
    dst = OUT / "extractor"
    if (dst / "model.onnx").exists() and not FORCE:
        print("extractor: present, skipping"); return
    from huggingface_hub import snapshot_download
    from optimum.onnxruntime import ORTModelForTokenClassification
    pin = PINS["extractor"]
    src = Path(snapshot_download(pin["repo"], revision=pin["revision"]))
    got = sha256(src / "model.safetensors")
    if got != pin["safetensors_sha256"]:
        sys.exit(f"extractor weights hash mismatch: {got} != {pin['safetensors_sha256']}")
    fp = WORK / "extractor-fp32"
    ORTModelForTokenClassification.from_pretrained(src, export=True).save_pretrained(fp)
    dst.mkdir(parents=True, exist_ok=True)
    if PRECISION == "int8":
        quantize(fp, "model.onnx", WORK / "extractor-q", per_channel=True)
        shutil.copy(WORK / "extractor-q/model_quantized.onnx", dst / "model.onnx")
    else:
        shutil.copy(fp / "model.onnx", dst / "model.onnx")
    id2label = json.loads((src / "config.json").read_text())["id2label"]
    finish(dst, src, {"kind": "token-classification", "source": pin["repo"], "revision": pin["revision"],
                      "license": pin["license"], "precision": PRECISION, "max_len": 512,
                      "id2label": id2label})
    print("extractor: done")


def build_gate():
    dst = OUT / "gate"
    if (dst / "model.onnx").exists() and not FORCE:
        print("gate: present, skipping"); return
    base, tr = PINS["gate_base"], PINS["gate_training"]
    data = REPO / tr["data"]
    if sha256(data) != tr["data_sha256"]:
        sys.exit("training data changed: update pins.json deliberately")
    pt = WORK / "gate-pt"  # kept in a volume, so a failed export does not repeat 30 minutes of training
    if FORCE or not (pt / "threshold.json").exists():
        shutil.rmtree(pt, ignore_errors=True)
        train(base, tr, data, pt)
    else:
        print("gate: reusing trained weights in", pt)
    export_gate(pt, dst, base, tr)


def train(base, tr, data, pt):
    subprocess.run([sys.executable, str(REPO / "tools/pii-bench/train_binary.py"), "--base", base["repo"],
                    "--revision", base["revision"], "--out", str(pt), "--epochs", str(tr["epochs"]),
                    "--max-len", str(tr["max_len"]), "--seed", str(tr["seed"]),
                    "--train", str(data)], check=True)


def export_gate(pt, dst, base, tr):
    from optimum.onnxruntime import ORTModelForSequenceClassification
    fp = WORK / "gate-fp32"
    ORTModelForSequenceClassification.from_pretrained(pt, export=True).save_pretrained(fp)
    quantize(fp, "model.onnx", WORK / "gate-q", per_channel=False)
    dst.mkdir(parents=True, exist_ok=True)
    shutil.copy(WORK / "gate-q/model_quantized.onnx", dst / "model.onnx")
    finish(dst, pt, {"kind": "sequence-classification", "positive_index": 1, "max_len": tr["max_len"],
                     "threshold": tr["threshold"], "base": base["repo"], "base_revision": base["revision"],
                     "seed": tr["seed"], "train_data_sha256": tr["data_sha256"], "precision": "int8"})
    print("gate: done")


def manifest():
    files = {str(p.relative_to(OUT)): sha256(p) for p in sorted(OUT.rglob("*")) if p.is_file() and p.name != "MANIFEST.json"}
    (OUT / "MANIFEST.json").write_text(json.dumps({"pins": PINS, "files": files}, indent=2, sort_keys=True) + "\n")


if __name__ == "__main__":
    WORK.mkdir(parents=True, exist_ok=True)
    OUT.mkdir(parents=True, exist_ok=True)
    build_extractor()
    build_gate()
    manifest()
    print("models ready in", OUT)
