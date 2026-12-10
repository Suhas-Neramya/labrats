#!/usr/bin/env python3
"""Score preds/*.jsonl against data/test.jsonl and print markdown tables.

    python evalbench.py --systems systems.json > results/tables.md

systems.json: [{"name": "...", "spans": ["file__mode", ...], "route_tamil": ["file__mode"], "gate": ["file__mode", 0.5]}]
  spans        union of the spans of these prediction files
  route_tamil  extra files whose spans are added only when the message has Tamil script
  gate         [file, threshold]: the file's binary score decides; extractor spans are kept only if it fires
A file with a score and no spans is a binary model; a file with spans is an extractor.
"""
import argparse, collections, json, re, sys

TYPES = ["PERSON", "ADDRESS", "DOB", "NIC", "PHONE", "PASSPORT", "TIN", "BANK", "EXAM", "VEHICLE"]
LANGS = ["en", "si", "ta", "singlish", "tanglish"]
DROP = re.compile(r"org|company|designation|qualif|disease|race|relig|gender|^age|language|occupation|country|state|time$|^time|account_type|sexual|political|employ|educ|blood|coordinate|^o$", re.I)
RULES = [
    ("PASSPORT", r"passport"), ("TIN", r"(^|[_ ])(tin|tax)|taxnum|tax"), ("EXAM", r"exam|index"),
    ("VEHICLE", r"vehicle|plate"), ("DOB", r"birth|dob"), ("NIC", r"(^|[_ ])nic($|[_ ])|national|idcard|ssn|social|identity card|unique_id"),
    ("BANK", r"bank|account|card|iban|swift"), ("PHONE", r"phone|tele|mobile|fax"),
    ("DOB", r"date"), ("ADDRESS", r"address|street|location|(^|[_ ])loc($|[_ ])|city|postcode|zip|county|building"),
    ("PERSON", r"person|(^|[_ ])per($|[_ ])|name|surname"),
    ("OTHER", r"email|password|username|user_name|url|link"),
]
TAMIL = re.compile("[஀-௿]")


def map_label(label):
    l = label.lower().replace("b-", "").replace("i-", "")
    if label in TYPES:
        return label
    if l == "date_time" or (DROP.search(l) and "date" not in l and "birth" not in l):
        return None
    for t, pat in RULES:
        if re.search(pat, l):
            return t
    return None


def load_preds(path):
    meta, rows = {}, {}
    for line in open(path, encoding="utf8"):
        d = json.loads(line)
        if "meta" in d:
            meta = d["meta"]
        else:
            rows[d["id"]] = d
    return meta, rows


def covered(g, spans):
    cov = set()
    for s in spans:
        for i in range(max(g["start"], s[0]), min(g["end"], s[1])):
            cov.add(i)
    return len(cov) / max(1, g["end"] - g["start"])


def spans_of(row):
    out = []
    for s in row.get("spans", []):
        t = map_label(s["label"])
        if t:
            out.append((s["start"], s["end"], t))
    return out


def pct(a, b):
    return "n/a" if b == 0 else f"{100*a/b:.1f}"


def score_system(gold, final, binary):
    """final: id -> spans; binary: id -> bool. Returns per-language stats."""
    out = {}
    for lang in LANGS + ["all"]:
        rows = [g for g in gold if lang == "all" or g["lang"] == lang]
        tp = fp = fn = tn = 0
        items = hit = hit_typed = gate_missed = 0
        pspans = pspans_ok = 0
        per_type = collections.defaultdict(lambda: [0, 0])
        for g in rows:
            b = binary[g["id"]]
            if g["contains_pii"]:
                tp += b; fn += (not b)
            else:
                fp += b; tn += (not b)
            sp = final[g["id"]]
            if not b:
                gate_missed += len(g["spans"])
            for gs in g["spans"]:
                items += 1
                c = covered(gs, [(s[0], s[1]) for s in sp]) >= 0.8
                ct = covered(gs, [(s[0], s[1]) for s in sp if s[2] == gs["type"]]) >= 0.8
                hit += c; hit_typed += ct
                per_type[gs["type"]][0] += c; per_type[gs["type"]][1] += 1
            for s in sp:
                pspans += 1
                if any(s[0] < gs["end"] and gs["start"] < s[1] for gs in g["spans"]):
                    pspans_ok += 1
        out[lang] = dict(bin_rec=pct(tp, tp + fn), bin_prec=pct(tp, tp + fp), fn=fn, fp=fp, items=items,
                         span_rec=pct(hit, items), span_rec_typed=pct(hit_typed, items), span_prec=pct(pspans_ok, pspans),
                         missed_items=items - hit, gate_missed=gate_missed, per_type={k: pct(v[0], v[1]) for k, v in per_type.items()})
    return out


def build(gold, system, cache):
    def get(name):
        if name not in cache:
            cache[name] = load_preds(f"preds/{name}.jsonl")
        return cache[name]
    final, binary, lat = {}, {}, []
    gate = system.get("gate")
    gmeta = grows = None
    if gate:
        gmeta, grows = get(gate[0])
    for g in gold:
        i = g["id"]
        sp = []
        for n in system.get("spans", []):
            sp += spans_of(get(n)[1][i])
        if TAMIL.search(g["text"]):
            for n in system.get("route_tamil", []):
                sp += spans_of(get(n)[1][i])
        if gate:
            on = grows[i]["score"] >= gate[1]
            sp = sp if on else []
            for n in system.get("spans_ungated", []):
                sp += spans_of(get(n)[1][i])
            binary[i] = on or bool(sp)
        elif system.get("binary_file"):
            on = get(system["binary_file"][0])[1][i]["score"] >= system["binary_file"][1]
            binary[i] = on
        else:
            binary[i] = bool(sp)
        final[i] = sp
    return final, binary


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--systems", default="systems.json")
    ap.add_argument("--json", default="results/scores.json")
    a = ap.parse_args()
    gold = [json.loads(l) for l in open("data/test.jsonl", encoding="utf8")]
    systems = json.load(open(a.systems))
    cache, allres = {}, {}
    for s in systems:
        try:
            final, binary = build(gold, s, cache)
        except FileNotFoundError as e:
            print(f"skip {s['name']}: {e}", file=sys.stderr)
            continue
        res = score_system(gold, final, binary)
        metas = [cache[n][0] for n in s.get("spans", []) + s.get("route_tamil", []) + ([s["gate"][0]] if s.get("gate") else []) + ([s["binary_file"][0]] if s.get("binary_file") else []) if n in cache]
        res["meta"] = {"p50_ms": sum(m.get("p50_ms", 0) for m in metas), "p95_ms": sum(m.get("p95_ms", 0) for m in metas),
                       "rss_mb": max([m.get("rss_mb", 0) for m in metas] or [0])}
        allres[s["name"]] = res
    json.dump(allres, open(a.json, "w"), indent=1, ensure_ascii=False)
    # binary-score threshold sweeps for scored files
    for name, (meta, rows) in list(cache.items()):
        sc = [(r["score"], g["contains_pii"]) for g in gold for r in [rows[g["id"]]] if r.get("score") is not None]
        if not sc:
            continue
        pos = sorted([s for s, p in sc if p])
        k = int(len(pos) * 0.01)
        thr = pos[k] if pos else 0.5
        tp = sum(1 for s, p in sc if p and s >= thr); fp = sum(1 for s, p in sc if not p and s >= thr)
        print(f"sweep {name}: thr for >=99% recall on test = {thr:.4f}, precision there {pct(tp, tp+fp)}", file=sys.stderr)


if __name__ == "__main__":
    main()
