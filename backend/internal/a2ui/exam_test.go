package a2ui

import (
	"encoding/json"
	"gov-ai/backend/internal/examoptions"
	"testing"
)

func TestExamLookupReturnsUniqueV091Surface(t *testing.T) {
	options := []examoptions.Exam{{ID: "al", Name: "Official A/L", Years: []examoptions.Year{{Label: "2025", Value: "2025"}}}}
	first, second := ExamLookup("", "", "", options, nil), ExamLookup("", "", "", options, nil)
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
	if len(components) != 5 {
		t.Fatalf("expected exam-only first stage components, got %d", len(components))
	}
	root := components[0].(map[string]any)
	if len(root["children"].([]any)) != 4 {
		t.Fatalf("first stage should have exam choice and continue only: %#v", root)
	}
}

func TestExamLookupOnlyRendersUnknownPublicContextAsInputs(t *testing.T) {
	known := ExamLookup("al", "2025", "", []examoptions.Exam{{ID: "al", Name: "Official A/L"}}, nil)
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
		if item["component"] == "TextField" || item["component"] == "ChoicePicker" {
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

func TestExamLookupKeepsCompositeYearLabelExact(t *testing.T) {
	options := []examoptions.Exam{{ID: "ol", Name: "Official O/L", Years: []examoptions.Year{{Label: "2025(2026)", Value: "2025(2026)"}}}}
	messages := ExamLookup("ol", "", "", options, options[0].Years)
	var update, data map[string]any
	_ = json.Unmarshal(messages[1], &update)
	_ = json.Unmarshal(messages[2], &data)
	components := update["updateComponents"].(map[string]any)["components"].([]any)
	for _, raw := range components {
		item := raw.(map[string]any)
		if item["id"] == "year" {
			choice := item["options"].([]any)[0].(map[string]any)
			if choice["label"] != "2025(2026)" || choice["value"] != "2025(2026)" {
				t.Fatalf("composite year altered: %#v", choice)
			}
		}
	}
	value := data["updateDataModel"].(map[string]any)["value"].(map[string]any)
	if value["year"] != "" {
		t.Fatalf("year was auto-selected: %#v", value)
	}
}
