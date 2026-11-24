package a2ui

import (
	"encoding/json"
	"testing"
)

func TestExamLookupReturnsUniqueV091Surface(t *testing.T) {
	first, second := ExamLookup("", ""), ExamLookup("", "")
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
	if len(components) != 7 {
		t.Fatalf("expected seven components for unknown context, got %d", len(components))
	}
	root := components[0].(map[string]any)
	if len(root["children"].([]any)) != 6 {
		t.Fatalf("root children missing form controls: %#v", root)
	}
}

func TestExamLookupOnlyRendersUnknownPublicContextAsInputs(t *testing.T) {
	known := ExamLookup("al", "2025")
	var update, data map[string]any
	_ = json.Unmarshal(known[1], &update)
	_ = json.Unmarshal(known[2], &data)
	components := update["updateComponents"].(map[string]any)["components"].([]any)
	if len(components) != 7 {
		t.Fatalf("known context should render known context, protected field, and submit controls, got %#v", components)
	}
	fields := map[string]bool{}
	for _, component := range components {
		item := component.(map[string]any)
		if item["component"] == "TextField" {
			fields[item["value"].(map[string]any)["path"].(string)] = true
		}
	}
	if fields["/exam"] || fields["/year"] || !fields["/indexNumber"] {
		t.Fatalf("unexpected fields for known context: %#v", fields)
	}
	value := data["updateDataModel"].(map[string]any)["value"].(map[string]any)
	if value["exam"] != "al" || value["year"] != "2025" || value["indexNumber"] != nil {
		t.Fatalf("unsafe or incorrect initial model: %#v", value)
	}
}
