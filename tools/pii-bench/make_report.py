#!/usr/bin/env python3
"""Turn results/scores.json into markdown tables. python make_report.py > results/tables.md"""
import json, sys
D = json.load(open("results/scores.json"))
L = ["en", "si", "ta", "singlish", "tanglish"]
TYPES = ["PERSON", "ADDRESS", "DOB", "NIC", "PHONE", "PASSPORT", "TIN", "BANK", "EXAM", "VEHICLE"]
PIPE = [n for n in D if n.startswith("PIPE ")]
SOLO = [n for n in D if not n.startswith("PIPE ")]


def row(cells):
    return "| " + " | ".join(str(c) for c in cells) + " |"


def table(title, head, rows):
    print(f"\n### {title}\n")
    print(row(head)); print(row(["---"] * len(head)))
    for r in rows:
        print(row(r))


def lat(n):
    m = D[n]["meta"]
    return (f"{m['p50_ms']:.0f}" if m["p50_ms"] else "<1", f"{m['p95_ms']:.0f}" if m["p95_ms"] else "<1", f"{m['rss_mb']:.0f}" if m["rss_mb"] else "-")


table("Overall (all 300 messages)", ["System", "Binary recall", "Binary precision", "Span recall", "Span recall, type must match", "Span precision", "p50 ms", "p95 ms", "RSS MB"],
      [[n, D[n]["all"]["bin_rec"], D[n]["all"]["bin_prec"], D[n]["all"]["span_rec"], D[n]["all"]["span_rec_typed"], D[n]["all"]["span_prec"], *lat(n)] for n in SOLO])
for key, title in (("bin_rec", "Binary 'contains PII' recall by language (%)"), ("bin_prec", "Binary precision by language (%)"),
                   ("span_rec", "Span recall by language (%)"), ("span_prec", "Span precision by language (%)")):
    table(title, ["System"] + L, [[n] + [D[n][l][key] for l in L] for n in SOLO if D[n]["all"]["items"]])
table("Span recall by entity type, all languages (%)", ["System"] + TYPES, [[n] + [D[n]["all"]["per_type"].get(t, "n/a") for t in TYPES] for n in SOLO])
if PIPE:
    table("Gate then extractor: leaked items by language (gold sensitive items not masked in the end / total)",
          ["Pipeline", "Clean msgs flagged (of 150)"] + L + ["all", "p95 ms (gate + extractor)"],
          [[n, D[n]["all"]["bin_prec"] and f"{D[n]['all']['fp']}/150"] + [f"{D[n][l]['gate_missed']} gate, {D[n][l]['missed_items']} total of {D[n][l]['items']}" for l in L + ['all']] + [lat(n)[1]] for n in PIPE])
