#!/usr/bin/env python3
"""Write systems.json from the files present in preds/. python make_systems.py"""
import glob, json, os
have = {os.path.basename(f)[:-6] for f in glob.glob("preds/*.jsonl")}
S = []
def add(name, **kw):
    need = kw.get("spans", []) + kw.get("route_tamil", []) + kw.get("spans_ungated", []) + [kw[k][0] for k in ("gate", "binary_file") if k in kw]
    if all(n in have for n in need):
        S.append({"name": name, **kw})

L1 = "go-layer1__rules"
add("Go layer 1 rules (regex only)", spans=[L1])
EXTRACTORS = {"Ramosh99 mixcode XLM-R": "ramosh_xlmr", "exentai Tamil NER": "exentai_tamil", "IndicNER (mirror)": "indicner",
              "MiniLM-L6 PII": "minilm_pii", "piiranha (reference, NC licence)": "piiranha_ref", "GLiNER multi-pii-v1": "gliner_multi_pii",
              "GLiNER knowledgator pii-base": "gliner_knowledgator", "GLiNER nullpii (ONNX)": "gliner_nullpii", "GLiNER2 fastino PII-multi": "gliner2_fastino"}
for label, f in EXTRACTORS.items():
    for mode in ("fp32", "onnx32", "int8", "int8pc"):
        add(f"{label} [{mode}]", spans=[f"{f}__{mode}"])
for label, f in EXTRACTORS.items():
    for mode in ("fp32", "int8"):
        if f in ("minilm_pii",):
            continue
        add(f"L1 + {label} [{mode}]", spans=[L1, f"{f}__{mode}"])
for mode in ("int8", "fp32"):
    add(f"Ensemble: Ramosh XLM-R + exentai on Tamil script [{mode}]", spans=[f"ramosh_xlmr__{mode}"], route_tamil=[f"exentai_tamil__{mode}"])
    add(f"Ensemble: Ramosh XLM-R + IndicNER on Tamil script [{mode}]", spans=[f"ramosh_xlmr__{mode}"], route_tamil=[f"indicner__{mode}"])
    add(f"L1 + ensemble (Ramosh + exentai on Tamil) [{mode}]", spans=[L1, f"ramosh_xlmr__{mode}"], route_tamil=[f"exentai_tamil__{mode}"])
BIN = {"PuxAI PII-Binary-Filter": "PII-Binary-Filter", "PuxAI Binary-Filter-Hard": "PII-Binary-Filter-Hard-gretel-pii-ready",
       "PuxAI Binary-Filter-Extreme-Recall-Fix": "PII-Binary-Filter-Extreme-Recall-Fix", "agentlans multilingual-e5-small": "multilingual-e5-small-pii-detector",
       "OWN e5-small fine-tune": "own_e5s", "OWN XLM-R base fine-tune": "own_xlmr", "OWN LaBSE + logistic": "own_labse_lr"}
for label, f in BIN.items():
    for mode in ("fp32", "onnx32", "int8"):
        add(f"BINARY {label} [{mode}] @0.5", binary_file=[f"{f}__{mode}", 0.5], spans=[])
        add(f"BINARY {label} [{mode}] @0.05", binary_file=[f"{f}__{mode}", 0.05], spans=[])
for mode in ("int8", "fp32"):
    for g in ("own_xlmr", "own_e5s"):
        for ex, exn in (("Ramosh", "ramosh_xlmr"),):
            add(f"PIPE gate {g} [{mode}] @0.05 -> {exn} [{mode}]", gate=[f"{g}__{mode}", 0.05], spans=[f"{exn}__{mode}"])
            add(f"PIPE gate {g} [{mode}] @0.05 -> ensemble [{mode}]", gate=[f"{g}__{mode}", 0.05], spans=[f"ramosh_xlmr__{mode}"], route_tamil=[f"exentai_tamil__{mode}"])
            add(f"PIPE gate {g} [{mode}] @0.05 -> ensemble + ungated L1 [{mode}]", gate=[f"{g}__{mode}", 0.05], spans=[f"ramosh_xlmr__{mode}"], route_tamil=[f"exentai_tamil__{mode}"], spans_ungated=[L1])
        add(f"PIPE gate {g} [{mode}] @0.05 -> GLiNER multi-pii", gate=[f"{g}__{mode}", 0.05], spans=["gliner_multi_pii__fp32"])
json.dump(S, open("systems.json", "w"), indent=1)
print(len(S), "systems")
