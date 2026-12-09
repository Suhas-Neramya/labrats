package connectors

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/jobs"
	"gov-ai/backend/internal/lookups"
)

var generatedDir = filepath.Join("..", "..", "..", "frontend", "src", "lib", "a2ui", "fixtures", "generated")

// TestGeneratedFormFixtures keeps every buildable tool form step as a fixture that
// forms.generated.test.ts feeds to the frontend parser.
func TestGeneratedFormFixtures(t *testing.T) {
	r := Default(Deps{Lookups: lookups.NewNativeClient(), Jobs: jobs.NewManager(jobs.NewMemoryStore())})
	suffix := regexp.MustCompile(`_[0-9a-f]{24}`)
	want := map[string]string{}
	for _, tool := range r.Tools() {
		if tool.InputSchema == nil || len(tool.InputSchema.Properties) == 0 {
			continue
		}
		_, allowed := r.Tool(tool.Name)
		steps, err := a2ui.FormFromTool(tool, nil, "en")
		if err != nil {
			if allowed {
				t.Errorf("%s is an allowed form tool but has no form: %v", tool.Name, err)
			}
			continue
		}
		if allowed {
			// The chat reply carries one createSurface; the UI parser rejects a list of several.
			shown, err := a2ui.GetServiceForm(r, tool.Name, nil, "en")
			if got := len(a2ui.OutcomeOf(shown.Data).A2UI); err != nil || got != 1 {
				t.Errorf("get_service_form for %s returned %d messages (err %v), want 1", tool.Name, got, err)
			}
		}
		for i, step := range steps {
			encoded, err := json.MarshalIndent(step.Surface, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			want[tool.Name+"_step"+strconv.Itoa(i)+".json"] = suffix.ReplaceAllString(string(encoded), "_0123456789abcdef01234567") + "\n"
		}
	}
	if len(want) == 0 {
		t.Fatal("no form fixtures were generated")
	}
	if os.Getenv("UPDATE_FIXTURES") != "" {
		if err := os.RemoveAll(generatedDir); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(generatedDir, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, body := range want {
			if err := os.WriteFile(filepath.Join(generatedDir, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	have, _ := filepath.Glob(filepath.Join(generatedDir, "*.json"))
	if len(have) != len(want) {
		t.Fatalf("%d generated fixtures on disk, %d built; run UPDATE_FIXTURES=1 go test ./internal/connectors", len(have), len(want))
	}
	for name, body := range want {
		if got, err := os.ReadFile(filepath.Join(generatedDir, name)); err != nil || string(got) != body {
			t.Errorf("%s differs; run UPDATE_FIXTURES=1 go test ./internal/connectors", name)
		}
	}
}
