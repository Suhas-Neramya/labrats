"""Tests for the PII sidecar.  Run from this directory:  python -m unittest -v

The pure-function tests need only numpy. The real-model tests load ./models (from `make pii-models`) through
PII_MODELS_DIR and are skipped, with a message, when it is absent. They also need onnxruntime and tokenizers.
"""
import json
import os
import statistics
import time
import unittest
from pathlib import Path

import server

MODELS = Path(os.environ.get("PII_MODELS_DIR", Path(__file__).resolve().parent.parent / "models"))
DATA = Path(os.environ.get("PII_BENCH_DATA", Path(__file__).resolve().parent.parent / "tools/pii-bench/data/test.jsonl"))
HAVE_MODELS = (MODELS / "gate/model.onnx").exists() and (MODELS / "extractor/model.onnx").exists()
SKIP = f"real models not found in {MODELS}: run `make pii-models` first"


class Windows(unittest.TestCase):
    def test_short_text_is_one_window(self):
        self.assertEqual(server.make_windows(10, 62, 46), [(0, 10)])
        self.assertEqual(server.make_windows(0, 62, 46), [(0, 0)])

    def test_windows_overlap_and_cover_everything(self):
        wins = server.make_windows(200, 62, 46)
        self.assertEqual(wins[0][0], 0)
        self.assertEqual(wins[-1][1], 200)
        for (a, b), (c, d) in zip(wins, wins[1:]):
            self.assertLess(c, b)  # overlap
            self.assertLessEqual(c, b - 1)
        self.assertTrue(all(b - a <= 62 for a, b in wins))


class Grouping(unittest.TestCase):
    TEXT = "Nimal Perera lives in Kandy"

    def test_b_i_tags_become_one_span(self):
        offsets = [(0, 5), (5, 12), (13, 18), (19, 21), (22, 27)]
        tags = ["B-PERSON", "I-PERSON", "O", "O", "B-LOCATION"]
        spans = server.group_entities(tags, [0.9, 0.8, 1, 1, 0.7], offsets, self.TEXT)
        self.assertEqual([(s["start"], s["end"], s["label"]) for s in spans], [(0, 12, "PERSON"), (22, 27, "LOCATION")])
        self.assertAlmostEqual(spans[0]["score"], 0.85)

    def test_i_after_a_different_label_starts_a_new_span(self):
        spans = server.group_entities(["B-PERSON", "I-LOCATION"], [1, 1], [(0, 5), (6, 12)], self.TEXT)
        self.assertEqual([s["label"] for s in spans], ["PERSON", "LOCATION"])

    def test_whitespace_is_trimmed(self):
        spans = server.group_entities(["B-PERSON"], [1], [(0, 6)], "Nimal  ")
        self.assertEqual((spans[0]["start"], spans[0]["end"]), (0, 5))

    def test_all_outside_gives_nothing(self):
        self.assertEqual(server.group_entities(["O", "O"], [1, 1], [(0, 5), (6, 12)], self.TEXT), [])

    def test_overlapping_window_spans_merge(self):
        a = {"start": 0, "end": 10, "label": "PERSON", "score": 0.5}
        b = {"start": 6, "end": 14, "label": "PERSON", "score": 0.9}
        c = {"start": 6, "end": 14, "label": "PHONE", "score": 0.9}
        out = server.merge_spans([b, a, c])
        self.assertEqual([(s["start"], s["end"], s["label"]) for s in out], [(0, 14, "PERSON"), (6, 14, "PHONE")])
        self.assertEqual(out[0]["score"], 0.9)


@unittest.skipUnless(HAVE_MODELS, SKIP)
class RealModels(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.gate = server.Gate(MODELS / "gate", threads=2)
        cls.extractor = server.Extractor(MODELS / "extractor", threads=2)
        cls.rows = [json.loads(l) for l in open(DATA, encoding="utf8")] if DATA.exists() else []

    def test_gate_recall_on_the_benchmark_set(self):
        if not self.rows:
            self.skipTest(f"benchmark data not found at {DATA}")
        pos = [r for r in self.rows if r["contains_pii"]]
        missed = [r["id"] for r in pos if self.gate.score(r["text"]) < 0.05]
        self.assertLessEqual(len(missed), 1, f"gate missed {missed}")  # benchmark: 0 of 150
        neg = [r for r in self.rows if not r["contains_pii"]]
        flagged = sum(self.gate.score(r["text"]) >= 0.05 for r in neg)
        self.assertLess(flagged / len(neg), 0.15, "gate flags too many clean messages")  # benchmark: 10 of 150

    def test_extractor_finds_names_and_ids_in_every_script(self):
        cases = [
            ("Hi, I'm Nadeeka Karunaratne. My phone is 0716279991.", ["Nadeeka Karunaratne", "0716279991"]),
            ("My NIC is 705816049v, please help", ["705816049v"]),
            ("මගේ නම කමල් පෙරේරා", ["කමල්"]),
            ("என் பெயர் சிவராசா, எண் 0771234567", ["0771234567"]),
        ]
        for text, wanted in cases:
            got = [text[s["start"]:s["end"]] for s in self.extractor.extract(text)]
            for w in wanted:
                self.assertTrue(any(w in g or g in w for g in got), f"{w!r} not found in {got} for {text!r}")

    def test_extractor_span_recall_on_the_benchmark_set(self):
        if not self.rows:
            self.skipTest(f"benchmark data not found at {DATA}")
        found = total = 0
        for r in (r for r in self.rows if r["contains_pii"]):
            spans = self.extractor.extract(r["text"])
            for g in r["spans"]:
                total += 1
                cov = {i for s in spans for i in range(max(g["start"], s["start"]), min(g["end"], s["end"]))}
                found += len(cov) / max(1, g["end"] - g["start"]) >= 0.8
        self.assertGreaterEqual(found / total, 0.95, f"span recall {found}/{total}")  # benchmark: 99.0% fp32

    def test_long_text_is_windowed_and_offsets_stay_absolute(self):
        filler = "The office opens at nine and closes at five. " * 120
        text = filler + "Call Nimal Perera on 0771234567 today. " + filler
        spans = self.extractor.extract(text)
        self.assertTrue(any(text[s["start"]:s["end"]] == "0771234567" for s in spans), spans)
        self.assertLess(self.gate.score(filler), 0.5)
        self.assertGreater(self.gate.score(text), 0.5)

    def test_latency(self):
        texts = [r["text"] for r in self.rows[:60]] or ["My NIC is 705816049v"]
        gate_ms, ext_ms = [], []
        for t in texts:
            t0 = time.perf_counter(); self.gate.score(t); gate_ms.append((time.perf_counter() - t0) * 1000)
            t0 = time.perf_counter(); self.extractor.extract(t); ext_ms.append((time.perf_counter() - t0) * 1000)
        q = lambda xs, p: sorted(xs)[min(len(xs) - 1, int(len(xs) * p))]
        print(f"\nlatency in-process, ms: gate p50 {statistics.median(gate_ms):.1f} p95 {q(gate_ms, .95):.1f}; "
              f"extractor p50 {statistics.median(ext_ms):.1f} p95 {q(ext_ms, .95):.1f}")
        self.assertLess(q(gate_ms, .95), 1000)


if __name__ == "__main__":
    unittest.main()
