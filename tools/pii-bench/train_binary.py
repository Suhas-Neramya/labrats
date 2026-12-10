#!/usr/bin/env python3
"""Fine-tune a small multilingual encoder as a binary 'contains PII' classifier on data/train.jsonl
(synthetic). 10% of the training set is held out as a dev set to tune the threshold for recall >= 99%.
The 300-message test set is never read here.

    python train_binary.py --base intfloat/multilingual-e5-small --out /models/e5s --epochs 3
"""
import argparse, json, random, time
import numpy as np, torch
from transformers import AutoModelForSequenceClassification, AutoTokenizer

ap = argparse.ArgumentParser()
ap.add_argument("--base", required=True)
ap.add_argument("--out", required=True)
ap.add_argument("--epochs", type=int, default=3)
ap.add_argument("--lr", type=float, default=3e-5)
ap.add_argument("--bs", type=int, default=32)
ap.add_argument("--max-len", type=int, default=96)
ap.add_argument("--train", default="data/train.jsonl")
ap.add_argument("--seed", type=int, default=1)
ap.add_argument("--revision", default=None, help="pin the base model to a Hugging Face commit")
a = ap.parse_args()
torch.set_num_threads(4)
random.seed(a.seed); np.random.seed(a.seed); torch.manual_seed(a.seed)
torch.use_deterministic_algorithms(True, warn_only=True)
rows = [json.loads(l) for l in open(a.train, encoding="utf8")]
random.shuffle(rows)
cut = int(len(rows) * 0.9)
tr, dev = rows[:cut], rows[cut:]
tok = AutoTokenizer.from_pretrained(a.base, revision=a.revision)
model = AutoModelForSequenceClassification.from_pretrained(a.base, revision=a.revision, num_labels=2, id2label={0: "NO_PII", 1: "PII"}, label2id={"NO_PII": 0, "PII": 1})
opt = torch.optim.AdamW(model.parameters(), lr=a.lr, weight_decay=0.01)
steps = a.epochs * (len(tr) // a.bs)
sched = torch.optim.lr_scheduler.LambdaLR(opt, lambda s: min(1.0, (s + 1) / (0.06 * steps)) * max(0.0, (steps - s) / steps))


def batch(rs):
    enc = tok([r["text"] for r in rs], return_tensors="pt", padding=True, truncation=True, max_length=a.max_len)
    return enc, torch.tensor([int(r["contains_pii"]) for r in rs])


def scores(rs):
    model.eval(); out = []
    with torch.no_grad():
        for i in range(0, len(rs), 64):
            enc, _ = batch(rs[i:i + 64])
            out += torch.softmax(model(**enc).logits, -1)[:, 1].tolist()
    return np.array(out)


t0, step = time.time(), 0
for ep in range(a.epochs):
    random.shuffle(tr); model.train()
    for i in range(0, len(tr) - a.bs + 1, a.bs):
        enc, y = batch(tr[i:i + a.bs])
        loss = torch.nn.functional.cross_entropy(model(**enc).logits, y)
        loss.backward(); torch.nn.utils.clip_grad_norm_(model.parameters(), 1.0)
        opt.step(); sched.step(); opt.zero_grad(); step += 1
        if step % 50 == 0:
            print(f"ep {ep} step {step}/{steps} loss {loss.item():.4f} {time.time()-t0:.0f}s", flush=True)
s = scores(dev); y = np.array([int(r["contains_pii"]) for r in dev])
pos = np.sort(s[y == 1])
thr = float(pos[int(len(pos) * 0.005)])  # dev recall >= 99.5%
rec = float((s[y == 1] >= thr).mean()); prec = float(((s >= thr) & (y == 1)).sum() / max(1, (s >= thr).sum()))
acc = float(((s >= 0.5) == (y == 1)).mean())
print(json.dumps({"dev_n": len(dev), "dev_acc@0.5": acc, "thr_recall99.5": thr, "dev_recall": rec, "dev_precision": prec, "train_s": time.time() - t0}))
model.save_pretrained(a.out); tok.save_pretrained(a.out)
json.dump({"threshold": thr, "dev_recall": rec, "dev_precision": prec, "dev_acc@0.5": acc}, open(a.out + "/threshold.json", "w"))
