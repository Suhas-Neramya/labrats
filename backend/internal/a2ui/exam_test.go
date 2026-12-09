package a2ui

import (
	"encoding/json"
	"fmt"
	"gov-ai/backend/internal/examoptions"
	"reflect"
	"strings"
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

var testExams = []examoptions.Exam{
	{ID: "al", Name: "Official A/L", Years: []examoptions.Year{{Label: "2025", Value: "2025"}}},
	{ID: "ol", Name: "Official O/L", Years: []examoptions.Year{{Label: "2025(2026)", Value: "2025(2026)"}}},
	{ID: "scholarship", Name: "Official Scholarship", Years: []examoptions.Year{{Label: "2025", Value: "2025"}}},
}

func yearsOf(id string) []examoptions.Year {
	for _, e := range testExams {
		if e.ID == id {
			return e.Years
		}
	}
	return nil
}

func TestExamLookupReturnsUniqueV1Surface(t *testing.T) {
	first, second := view(t, ExamLookup("", "", "", testExams, nil)), view(t, ExamLookup("", "", "", testExams, nil))
	if first.CreateSurface.SurfaceID == second.CreateSurface.SurfaceID {
		t.Fatal("surface ids must be unique")
	}
	if first.Version != "1.0" || first.CreateSurface.CatalogID != CatalogID {
		t.Fatalf("unexpected protocol: %v %v", first.Version, first.CreateSurface.CatalogID)
	}
	if len(first.CreateSurface.Components) != 5 {
		t.Fatalf("expected root, title, exam choice and continue only, got %d components", len(first.CreateSurface.Components))
	}
	if children := first.component("root")["children"].([]any); !reflect.DeepEqual(children, []any{"title", "exam", "prepare"}) {
		t.Fatalf("first stage children: %#v", children)
	}
	exam := first.component("exam")
	if !reflect.DeepEqual(exam["value"], map[string]any{"@path": "/exam"}) || exam["@checks"] == nil || len(exam["options"].([]any)) != 3 {
		t.Fatalf("exam picker needs an @path binding, a required check and all options: %#v", exam)
	}
	if !reflect.DeepEqual(first.CreateSurface.DataModel, map[string]any{"exam": []any{}, "year": []any{}, "index": ""}) {
		t.Fatalf("model: %#v", first.CreateSurface.DataModel)
	}
	if first.component("title")["text"] != "### Start an examination results lookup" || first.component("title")["variant"] == "h3" {
		t.Fatalf("heading must be a Markdown marker, not the removed h3 variant: %#v", first.component("title"))
	}
}

func TestExamLookupKeepsExamPickerAndAlwaysShowsYearPicker(t *testing.T) {
	known := view(t, ExamLookup("al", "2025", "A notice", testExams, yearsOf("al")))
	want := []any{"title", "notice", "exam", "year", "index_hint", "index", "submit"}
	if children := known.component("root")["children"].([]any); !reflect.DeepEqual(children, want) {
		t.Fatalf("children: %#v", children)
	}
	for _, id := range []string{"exam_context", "year_context", "prepare"} {
		if known.component(id) != nil {
			t.Fatalf("%s should be gone", id)
		}
	}
	if known.component("year")["component"] != "ChoicePicker" || known.component("index_hint")["variant"] != "caption" {
		t.Fatalf("year/hint wrong")
	}
	model := known.CreateSurface.DataModel
	if !reflect.DeepEqual(model["exam"], []any{"al"}) || !reflect.DeepEqual(model["year"], []any{"2025"}) || model["index"] != "" {
		t.Fatalf("unsafe or incorrect initial model: %#v", model)
	}
	noYear := view(t, ExamLookup("al", "", "", testExams, yearsOf("al")))
	if !reflect.DeepEqual(noYear.CreateSurface.DataModel["year"], []any{}) {
		t.Fatalf("year auto-selected: %#v", noYear.CreateSurface.DataModel)
	}
}

func TestExamLookupIndexCheckFollowsExam(t *testing.T) {
	for exam, c := range map[string][2]string{"ol": {`^\d{8}$`, "8 digits"}, "al": {`^\d{7}$`, "7 digits"}, "scholarship": {`^\d{7}$`, "7 digits"}} {
		v := view(t, ExamLookup(exam, "2025", "", testExams, yearsOf(exam)))
		check := v.component("index")["@checks"].([]any)[0].(map[string]any)["condition"].(map[string]any)
		if check["@call"] != "regex" || check["args"].(map[string]any)["pattern"] != c[0] {
			t.Fatalf("%s: wrong index check %#v", exam, check)
		}
		if !strings.Contains(v.component("index_hint")["text"].(string), c[1]) {
			t.Fatalf("%s: wrong hint %#v", exam, v.component("index_hint"))
		}
	}
}

func TestExamLookupKeepsCompositeYearLabelExact(t *testing.T) {
	v := view(t, ExamLookup("ol", "", "", testExams, yearsOf("ol")))
	choice := v.component("year")["options"].([]any)[0].(map[string]any)
	if choice["label"] != "2025(2026)" || choice["value"] != "2025(2026)" {
		t.Fatalf("composite year altered: %#v", choice)
	}
}

type updateView struct {
	Components []map[string]any
	Model      map[string]any
}

// fold applies ExamLookupUpdate messages onto a surface the way the client does:
// replace components by id, write model paths, drop components unreachable from root.
func fold(t *testing.T, base []json.RawMessage, updates []json.RawMessage) (string, []map[string]any, map[string]any) {
	t.Helper()
	b := view(t, base).CreateSurface
	byID := map[string]map[string]any{}
	order := []string{}
	for _, c := range b.Components {
		byID[c["id"].(string)] = c
		order = append(order, c["id"].(string))
	}
	model := b.DataModel
	for _, raw := range updates {
		var m struct {
			UpdateComponents *struct {
				SurfaceID  string           `json:"surfaceId"`
				Components []map[string]any `json:"components"`
			} `json:"updateComponents"`
			UpdateDataModel *struct {
				SurfaceID string `json:"surfaceId"`
				Path      string `json:"path"`
				Value     any    `json:"value"`
			} `json:"updateDataModel"`
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		switch {
		case m.UpdateComponents != nil:
			if m.UpdateComponents.SurfaceID != b.SurfaceID {
				t.Fatal("surface id changed")
			}
			for _, c := range m.UpdateComponents.Components {
				id := c["id"].(string)
				if byID[id] == nil {
					order = append(order, id)
				}
				byID[id] = c
			}
		case m.UpdateDataModel != nil:
			if m.UpdateDataModel.SurfaceID != b.SurfaceID {
				t.Fatal("surface id changed")
			}
			model[strings.TrimPrefix(m.UpdateDataModel.Path, "/")] = m.UpdateDataModel.Value
		}
	}
	reach := map[string]bool{}
	var walk func(id string)
	walk = func(id string) {
		c := byID[id]
		if c == nil || reach[id] {
			return
		}
		reach[id] = true
		if kids, ok := c["children"].([]any); ok {
			for _, k := range kids {
				walk(k.(string))
			}
		}
		if child, ok := c["child"].(string); ok {
			walk(child)
		}
	}
	walk("root")
	var out []map[string]any
	for _, id := range order {
		if reach[id] {
			out = append(out, byID[id])
		}
	}
	return b.SurfaceID, out, model
}

func TestExamLookupUpdateFoldsToTheTargetSurface(t *testing.T) {
	cases := []struct{ exam, year, notice string }{
		{"al", "2025", ""}, {"ol", "2025(2026)", ""}, {"scholarship", "2025", ""},
		{"al", "", "Year not offered."}, {"ol", "", ""}, {"", "", "Not offered."},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s/%s", tc.exam, tc.year), func(t *testing.T) {
			base := ExamLookup("", "", "", testExams, nil)
			id := view(t, base).CreateSurface.SurfaceID
			updates, err := ExamLookupUpdate(id, tc.exam, tc.year, tc.notice, testExams, yearsOf(tc.exam))
			if err != nil {
				t.Fatal(err)
			}
			if err := Validate(updates); err != nil {
				t.Fatal(err)
			}
			gotID, comps, model := fold(t, base, updates)
			want := view(t, ExamLookup(tc.exam, tc.year, tc.notice, testExams, yearsOf(tc.exam))).CreateSurface
			if gotID != id || len(comps) != len(want.Components) {
				t.Fatalf("component count %d != %d", len(comps), len(want.Components))
			}
			byID := map[string]map[string]any{}
			for _, c := range comps {
				byID[c["id"].(string)] = c
			}
			for _, c := range want.Components {
				if !reflect.DeepEqual(byID[c["id"].(string)], c) {
					t.Fatalf("component %v differs: %#v", c["id"], byID[c["id"].(string)])
				}
			}
			if !reflect.DeepEqual(model, want.DataModel) {
				t.Fatalf("model %#v != %#v", model, want.DataModel)
			}
			if err := validateTree(byID); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestExamLookupUpdateLeavesIndexAloneAndChecksSurfaceID(t *testing.T) {
	id := "exam_lookup_0123456789abcdef01234567"
	updates, err := ExamLookupUpdate(id, "ol", "", "", testExams, yearsOf("ol"))
	if err != nil || len(updates) != 3 {
		t.Fatalf("%v %d", err, len(updates))
	}
	if strings.Contains(string(updates[1])+string(updates[2]), "/index") {
		t.Fatal("update touches /index")
	}
	for _, bad := range []string{"", "exam_lookup_x", "other_0123456789abcdef01234567"} {
		if _, err := ExamLookupUpdate(bad, "ol", "", "", testExams, nil); err == nil {
			t.Fatalf("accepted surface id %q", bad)
		}
	}
}
