// Package surfacefix keeps the surfaces and jobs the backend can emit as JSON
// fixtures that the frontend contract test (surfaces.contract.test.ts) feeds to
// its parser and renderer. Only tests import it.
package surfacefix

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// Dir is the fixture directory, found from this file so any test package can use it.
var Dir = func() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "frontend", "src", "lib", "a2ui", "fixtures", "surfaces")
}()

var randomID = regexp.MustCompile(`_[0-9a-f]{24}`)

// Check compares the fixtures with the given prefix on disk with want (name
// without extension to value). UPDATE_FIXTURES=1 rewrites them.
func Check(t *testing.T, prefix string, want map[string]any) {
	t.Helper()
	if len(want) == 0 {
		t.Fatalf("no %s fixtures were generated", prefix)
	}
	encoded := map[string]string{}
	for name, value := range want {
		body, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		encoded[prefix+name+".json"] = randomID.ReplaceAllString(string(body), "_0123456789abcdef01234567") + "\n"
	}
	have, _ := filepath.Glob(filepath.Join(Dir, prefix+"*.json"))
	if os.Getenv("UPDATE_FIXTURES") != "" {
		if err := os.MkdirAll(Dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, path := range have {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}
		for name, body := range encoded {
			if err := os.WriteFile(filepath.Join(Dir, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	if len(have) != len(encoded) {
		t.Fatalf("%d %s fixtures on disk, %d built; run UPDATE_FIXTURES=1 go test ./internal/...", len(have), prefix, len(encoded))
	}
	for name, body := range encoded {
		if got, err := os.ReadFile(filepath.Join(Dir, name)); err != nil || string(got) != body {
			t.Errorf("%s differs; run UPDATE_FIXTURES=1 go test ./internal/...", strings.TrimSuffix(name, ".json"))
		}
	}
}
