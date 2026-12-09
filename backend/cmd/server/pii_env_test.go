package main

import (
	"os"
	"testing"
)

// The route tests build the server without the local PII model service; layer 1 alone is intended here.
func TestMain(m *testing.M) {
	_ = os.Setenv("PII_MODELS", "off")
	os.Exit(m.Run())
}
