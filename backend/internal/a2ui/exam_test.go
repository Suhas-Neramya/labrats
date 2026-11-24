package a2ui

import (
	"encoding/json"
	"testing"
)

func TestExamLookupReturnsUniqueV091Surface(t *testing.T) {
	first, second := ExamLookup(), ExamLookup()
	if len(first) != 3 || len(second) != 3 {
		t.Fatalf("expected create/components/model messages; got %d and %d", len(first), len(second))
	}
	var create1, create2 map[string]any
	if err := json.Unmarshal(first[0], &create1); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(second[0], &create2); err != nil {
		t.Fatal(err)
	}
	getID := func(message map[string]any) string {
		return message["createSurface"].(map[string]any)["surfaceId"].(string)
	}
	if getID(create1) == getID(create2) {
		t.Fatal("surface ids must be unique")
	}
	if create1["version"] != "v0.9.1" {
		t.Fatalf("unexpected protocol version: %v", create1["version"])
	}
	var update map[string]any
	if err := json.Unmarshal(first[1], &update); err != nil {
		t.Fatal(err)
	}
	components := update["updateComponents"].(map[string]any)["components"].([]any)
	if len(components) != 10 {
		t.Fatalf("expected 10 components, got %d", len(components))
	}
}
