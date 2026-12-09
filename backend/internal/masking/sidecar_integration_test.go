package masking

import (
	"bufio"
	"encoding/json"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

// Runs against a live sidecar with the real models: PII_SIDECAR_URL=http://127.0.0.1:8090 go test -run Integration
// (make test-pii-models starts one). Skipped without the URL. PII_BENCH_DATA points at tools/pii-bench/data/test.jsonl.
func TestSidecarIntegrationRealModels(t *testing.T) {
	url := os.Getenv("PII_SIDECAR_URL")
	if url == "" {
		t.Skip("PII_SIDECAR_URL is not set: start the sidecar on ./models (make test-pii-models) to run the real-model test")
	}
	sc, err := NewSidecar(url, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := newMasker(t)
	m, err := WithLocalModels(s, sc, sc, DefaultGateThreshold)
	if err != nil {
		t.Fatal(err)
	}

	out, err := m.Mask(t.Context(), scope, "Hi, I'm Nadeeka Karunaratne of 12 Temple Road, Kandy. My NIC is 705816049v.")
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"Nadeeka", "Karunaratne", "705816049"} {
		if strings.Contains(placeholderRE.ReplaceAllString(out, ""), raw) {
			t.Fatalf("%q left in %q", raw, out)
		}
	}

	path := os.Getenv("PII_BENCH_DATA")
	if path == "" {
		t.Log("PII_BENCH_DATA not set: skipping the benchmark-set pass")
		return
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var leaks, spans int
	var ms []float64
	in := bufio.NewScanner(f)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	for in.Scan() {
		var r struct {
			ID          string `json:"id"`
			Text        string `json:"text"`
			ContainsPII bool   `json:"contains_pii"`
			Spans       []struct {
				Start, End int
				Type       string
			} `json:"spans"`
		}
		if err := json.Unmarshal(in.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		masked, err := m.Mask(t.Context(), Scope{OwnerID: "o", ChatID: r.ID}, r.Text)
		ms = append(ms, float64(time.Since(start).Microseconds())/1000)
		if err != nil {
			t.Fatalf("%s: %v", r.ID, err)
		}
		bare := placeholderRE.ReplaceAllString(masked, "")
		runes := []rune(r.Text)
		for _, sp := range r.Spans {
			spans++
			if strings.Contains(bare, string(runes[sp.Start:sp.End])) {
				leaks++
			}
		}
	}
	sort.Float64s(ms)
	t.Logf("end to end Mask (layer 1, gate, extractor, vault, HTTP): n=%d p50=%.1fms p95=%.1fms max=%.1fms", len(ms), ms[len(ms)/2], ms[len(ms)*95/100], slices.Max(ms))
	t.Logf("leaked values: %d of %d", leaks, spans)
	// Benchmark (research note 25): 3 of 297 leak with fp32 extractor and layer 1. Allow some slack for the int8 gate.
	if float64(leaks) > 0.03*float64(spans) {
		t.Fatalf("%d of %d labelled values left unmasked", leaks, spans)
	}
}
