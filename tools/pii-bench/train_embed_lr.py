#!/usr/bin/env python3
"""Frozen sentence-embedding model (LaBSE by default) + logistic regression head, binary 'contains PII'.
Same dev split and threshold rule as train_binary.py.  python train_embed_lr.py --out /models/labse_lr"""
import argparse, json, random, time, joblib
import numpy as np
from sentence_transformers import SentenceTransformer
from sklearn.linear_model import LogisticRegression

ap = argparse.ArgumentParser()
ap.add_argument("--base", default="sentence-transformers/LaBSE")
ap.add_argument("--out", required=True)
ap.add_argument("--train", default="data/train.jsonl")
a = ap.parse_args()
random.seed(1)
rows = [json.loads(l) for l in open(a.train, encoding="utf8")]
random.shuffle(rows)
cut = int(len(rows) * 0.9)
tr, dev = rows[:cut], rows[cut:]
enc = SentenceTransformer(a.base, device="cpu")
t0 = time.time()
X = enc.encode([r["text"] for r in tr], batch_size=64, show_progress_bar=False)
Xd = enc.encode([r["text"] for r in dev], batch_size=64, show_progress_bar=False)
clf = LogisticRegression(max_iter=2000, C=4.0).fit(X, [int(r["contains_pii"]) for r in tr])
s = clf.predict_proba(Xd)[:, 1]; y = np.array([int(r["contains_pii"]) for r in dev])
pos = np.sort(s[y == 1]); thr = float(pos[int(len(pos) * 0.005)])
rec = float((s[y == 1] >= thr).mean()); prec = float(((s >= thr) & (y == 1)).sum() / max(1, (s >= thr).sum()))
print(json.dumps({"thr": thr, "dev_recall": rec, "dev_precision": prec, "acc@0.5": float(((s >= .5) == (y == 1)).mean()), "s": time.time() - t0}))
enc.save(a.out + "/st"); joblib.dump(clf, a.out + "/lr.joblib")
json.dump({"threshold": thr, "dev_recall": rec, "dev_precision": prec}, open(a.out + "/threshold.json", "w"))
