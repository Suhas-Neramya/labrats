package a2ui

import (
	"encoding/json"
	"gov-ai/backend/internal/examoptions"
	"reflect"
	"testing"
)

type surfaceView struct {
	Version       string `json:"version"`
	CreateSurface struct {
		SurfaceID  string           `json:"surfaceId"`
		CatalogID  string           `json:"catalogId"`
		DataModel  map[string]any   `json:"dataModel"`
		Components []map[string]any `json:"components"`
	} `json:"createSurface"`
}

func view(t *testing.T, messages []json.RawMessage) surfaceView {
	t.Helper()
	if len(messages) != 1 {
		t.Fatalf("a v1.0 surface is one createSurface message, got %d", len(messages))
	}
	var v surfaceView
	if err := json.Unmarshal(messages[0], &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (v surfaceView) component(id string) map[string]any {
	for _, c := range v.CreateSurface.Components {
		if c["id"] == id {
			return c
		}
	}
	return nil
}

func TestExamLookupReturnsUniqueV1Surface(t *testing.T) {
	options := []examoptions.Exam{{ID: "al", Name: "Official A/L", Years: []examoptions.Year{{Label: "2025", Value: "2025"}}}}
	first, second := view(t, ExamLookup("", "", "", options, nil)), view(t, ExamLookup("", "", "", options, nil))
	if first.CreateSurface.SurfaceID == second.CreateSurface.SurfaceID {
		t.Fatal("surface ids must be unique")
	}
	if first.Version != "1.0" || first.CreateSurface.CatalogID != CatalogID {
		t.Fatalf("unexpected protocol: %v %v", first.Version, first.CreateSurface.CatalogID)
	}
	if len(first.CreateSurface.Components) != 5 {
		t.Fatalf("expected title, exam choice and continue only, got %d components", len(first.CreateSurface.Components))
	}
	if children := first.component("root")["children"].([]any); len(children) != 3 {
		t.Fatalf("first stage should have title, exam choice and continue: %#v", children)
	}
	exam := first.component("exam")
	if !reflect.DeepEqual(exam["value"], map[string]any{"@path": "/exam"}) || exam["@checks"] == nil {
		t.Fatalf("exam picker needs an @path binding and a required check: %#v", exam)
	}
	if first.component("title")["text"] != "### Start an examination results lookup" || first.component("title")["variant"] == "h3" {
		t.Fatalf("heading must be a Markdown marker, not the removed h3 variant: %#v", first.component("title"))
	}
}

func TestExamLookupOnlyRendersUnknownPublicContextAsInputs(t *testing.T) {
	known := view(t, ExamLookup("al", "2025", "", []examoptions.Exam{{ID: "al", Name: "Official A/L"}}, nil))
	if len(known.CreateSurface.Components) != 7 {
		t.Fatalf("known context should render context, protected field and submit controls, got %#v", known.CreateSurface.Components)
	}
	fields := map[string]bool{}
	for _, item := range known.CreateSurface.Components {
		if item["component"] == "TextField" || item["component"] == "ChoicePicker" {
			fields[item["value"].(map[string]any)["@path"].(string)] = true
		}
	}
	if fields["/exam"] || fields["/year"] || !fields["/indexNumber"] {
		t.Fatalf("unexpected fields for known context: %#v", fields)
	}
	model := known.CreateSurface.DataModel
	if !reflect.DeepEqual(model["exam"], []any{"al"}) || !reflect.DeepEqual(model["year"], []any{"2025"}) || model["indexNumber"] != "" {
		t.Fatalf("unsafe or incorrect initial model: %#v", model)
	}
}

func TestExamLookupIndexCheckFollowsExam(t *testing.T) {
	for exam, pattern := range map[string]string{"ol": `^\d{8}$`, "al": `^\d{7}$`, "scholarship": `^\d{7}$`} {
		v := view(t, ExamLookup(exam, "2025", "", nil, nil))
		check := v.component("index")["@checks"].([]any)[0].(map[string]any)["condition"].(map[string]any)
		if check["@call"] != "regex" || check["args"].(map[string]any)["pattern"] != pattern {
			t.Fatalf("%s: wrong index check %#v", exam, check)
		}
	}
}

func TestExamLookupKeepsCompositeYearLabelExact(t *testing.T) {
	options := []examoptions.Exam{{ID: "ol", Name: "Official O/L", Years: []examoptions.Year{{Label: "2025(2026)", Value: "2025(2026)"}}}}
	v := view(t, ExamLookup("ol", "", "", options, options[0].Years))
	choice := v.component("year")["options"].([]any)[0].(map[string]any)
	if choice["label"] != "2025(2026)" || choice["value"] != "2025(2026)" {
		t.Fatalf("composite year altered: %#v", choice)
	}
	if !reflect.DeepEqual(v.CreateSurface.DataModel["year"], []any{}) {
		t.Fatalf("year was auto-selected: %#v", v.CreateSurface.DataModel)
	}
}
