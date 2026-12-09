package main

import (
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"gov-ai/backend/internal/masking"
)

// withLocalModels adds masking layer 2: the local gate and extractor behind PII_SIDECAR_URL.
// Without a URL the server refuses to start, unless PII_MODELS=off says layer 1 alone is intended (local development).
// When the sidecar is down at run time, Mask fails and the chat refuses the message.
func withLocalModels(base masking.Masker) masking.Masker {
	url := strings.TrimSpace(os.Getenv("PII_SIDECAR_URL"))
	if url == "" {
		if os.Getenv("PII_MODELS") == "off" {
			log.Print("masking layer 2 is off (PII_MODELS=off): only the layer 1 rules run, so names and addresses are not masked")
			return base
		}
		log.Fatal("masking layer 2 needs PII_SIDECAR_URL (the local PII model service); set PII_MODELS=off to run layer 1 only")
	}
	timeout := masking.DefaultSidecarTimeout
	if v := os.Getenv("PII_TIMEOUT_MS"); v != "" {
		ms, err := strconv.Atoi(v)
		if err != nil || ms <= 0 {
			log.Fatal("PII_TIMEOUT_MS must be a positive number of milliseconds")
		}
		timeout = time.Duration(ms) * time.Millisecond
	}
	threshold := masking.DefaultGateThreshold
	if v := os.Getenv("PII_GATE_THRESHOLD"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f <= 0 || f >= 1 {
			log.Fatal("PII_GATE_THRESHOLD must be between 0 and 1 (exclusive)")
		}
		threshold = f
	}
	sidecar, err := masking.NewSidecar(url, timeout)
	if err != nil {
		log.Fatal("cannot initialize masking layer 2: ", err)
	}
	m, err := masking.WithLocalModels(base, sidecar, sidecar, threshold)
	if err != nil {
		log.Fatal("cannot initialize masking layer 2: ", err)
	}
	return m
}
