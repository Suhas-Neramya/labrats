package a2ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gov-ai/backend/internal/examoptions"
)

var idSuffix = regexp.MustCompile(`_[0-9a-f]{24}`)

func fixtureMessages(t *testing.T, name string) []json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var messages []json.RawMessage
	if err := json.Unmarshal(raw, &messages); err != nil {
		t.Fatal(err)
	}
	return messages
}

func TestSpecExampleFixturePassesValidator(t *testing.T) {
	if err := Validate(fixtureMessages(t, "spec_example.json")); err != nil {
		t.Fatal(err)
	}
}

// The frontend keeps a copy of these fixtures (frontend/src/lib/a2ui/fixtures)
// and renders each one in its own tests. Run with UPDATE_FIXTURES=1 to rewrite
// both copies after an intentional builder change.
func TestBuilderOutputMatchesGoldenFixtures(t *testing.T) {
	exams := []examoptions.Exam{{ID: "al", Name: "G.C.E. Advanced Level"}, {ID: "ol", Name: "G.C.E. Ordinary Level"}}
	years := []examoptions.Year{{Label: "2025", Value: "2025"}, {Label: "2025(2026)", Value: "2025(2026)"}}
	result, err := ExamResult(ResultData{Exam: "G.C.E. Advanced Level", Year: "2025", CandidateName: "Candidate", Subjects: []ResultSubject{{Subject: "Physics", Grade: "A"}}, Details: "District rank: 12"})
	if err != nil {
		t.Fatal(err)
	}
	layout, err := ParseLayout([]byte(goodLayout))
	if err != nil {
		t.Fatal(err)
	}
	composed, err := layout.Bind(sampleResult)
	if err != nil {
		t.Fatal(err)
	}
	id := "exam_lookup_0123456789abcdef01234567"
	updateComponents, err := ExamLookupUpdate(id, "ol", "2025(2026)", "", exams, years)
	if err != nil {
		t.Fatal(err)
	}
	updateModel, err := UpdateDataModel(id, "", map[string]any{"exam": []string{}, "year": []string{}, "index": ""})
	if err != nil {
		t.Fatal(err)
	}
	deleted, err := DeleteSurface(id)
	if err != nil {
		t.Fatal(err)
	}
	sensitive, err := SensitiveValue("⟦pii:nic:0123456789abcdef0123456789abcdef⟧", "Your NIC number")
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string][]json.RawMessage{
		"exam_choose_exam.json":     ExamLookup("", "", "", exams, nil),
		"exam_choose_year.json":     ExamLookup("ol", "", "", exams, years),
		"exam_ready.json":           ExamLookup("ol", "2025(2026)", "Requested year was not offered.", exams, years),
		"update_components.json":    updateComponents,
		"update_data_model.json":    append(append([]json.RawMessage{}, updateComponents[1:]...), updateModel),
		"delete_surface.json":       {deleted},
		"doenets_services.json":     DoenetsServices(doenetsOptions()),
		"exam_result.json":          result,
		"exam_result_composed.json": composed,
		"sensitive_value.json":      sensitive,
	}
	for name, messages := range cases {
		if err := Validate(messages); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		pretty := make([]any, len(messages))
		for i, m := range messages {
			_ = json.Unmarshal(m, &pretty[i])
		}
		encoded, _ := json.MarshalIndent(pretty, "", "  ")
		got := idSuffix.ReplaceAllString(string(encoded), "_0123456789abcdef01234567") + "\n"
		path := filepath.Join("testdata", name)
		if os.Getenv("UPDATE_FIXTURES") != "" {
			for _, dir := range []string{"testdata", filepath.Join("..", "..", "..", "frontend", "src", "lib", "a2ui", "fixtures")} {
				_ = os.MkdirAll(dir, 0o755)
				if err := os.WriteFile(filepath.Join(dir, name), []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil || string(want) != got {
			t.Fatalf("%s differs from the builder output; run UPDATE_FIXTURES=1 go test ./internal/a2ui\n%s", name, got)
		}
	}
}

func TestValidateRejectsUnsafeOrOutdatedSurfaces(t *testing.T) {
	base := string(fixtureMessages(t, "spec_example.json")[0])
	mutate := func(from, to string) []json.RawMessage {
		if !strings.Contains(base, from) {
			t.Fatalf("fixture lacks %q", from)
		}
		return []json.RawMessage{json.RawMessage(strings.Replace(base, from, to, 1))}
	}
	bad := map[string][]json.RawMessage{
		"v0.9.1 version":     mutate(`"version":"1.0"`, `"version":"v0.9.1"`),
		"other catalog":      mutate(`v1_0/catalogs`, `v0_9/catalogs`),
		"unknown component":  mutate(`"component":"Text"`, `"component":"HTML"`),
		"v0.9 path binding":  mutate(`"value":{"@path":"/nic"}`, `"value":{"path":"/nic"}`),
		"bare checks":        mutate(`"@checks"`, `"checks"`),
		"h3 variant":         mutate(`"text":"Continue"`, `"text":"Continue","variant":"h3"`),
		"theme":              mutate(`"dataModel"`, `"theme":{},"dataModel"`),
		"unknown check call": mutate(`"@call":"regex"`, `"@call":"openUrl"`),
		"unknown button key": mutate(`"action":{"event"`, `"onclick":"alert(1)","action":{"event"`),
		"literal in context": mutate(`"context":{"nic":{"@path":"/nic"}}`, `"context":{"nic":"123456789V"}`),
		"missing child":      mutate(`"child":"go_l"`, `"child":"nope"`),
		"cycle":              mutate(`"children":["nic","go"]`, `"children":["nic","go","root"]`),
		"no root":            mutate(`"id":"root"`, `"id":"top"`),
		"bad surface id":     mutate(`nic_form_0123456789abcdef01234567`, `x`),
	}
	for name, messages := range bad {
		if Validate(messages) == nil {
			t.Errorf("%s: validator accepted an unsafe surface", name)
		}
	}
	if Validate(nil) == nil || Validate(append(fixtureMessages(t, "spec_example.json"), fixtureMessages(t, "spec_example.json")...)) == nil {
		t.Error("a surface must be exactly one message")
	}
}

// doenetsOptions lists the 16 official sections in the shape doenets.Form passes in.
func doenetsOptions() []any {
	ids := []string{"examresults", "examcalendar", "downloads", "gallery", "contactus", "tellcommissioner", "procurementnotices", "services", "news", "articles", "evaluationreports", "pastpapers", "otherexamresults", "statistics", "applicationcalledexams", "resultsreleased"}
	options := make([]any, 0, len(ids))
	for _, id := range ids {
		options = append(options, map[string]string{"label": id + " · Public", "value": id})
	}
	return options
}

func TestValidateUpdateMessages(t *testing.T) {
	const id = "exam_lookup_0123456789abcdef01234567"
	const other = "exam_lookup_aaaaaaaaaaaaaaaaaaaaaaaa"
	msg := func(kind, body string) json.RawMessage {
		return json.RawMessage(`{"version":"1.0","` + kind + `":` + body + `}`)
	}
	text := `{"id":"a","component":"Text","text":"hi"}`
	long := strings.Repeat("x", 501)
	good := map[string][]json.RawMessage{
		"components":       {msg("updateComponents", `{"surfaceId":"`+id+`","components":[`+text+`]}`)},
		"root column":      {msg("updateComponents", `{"surfaceId":"`+id+`","components":[{"id":"root","component":"Column","children":["a"]}]}`)},
		"model string":     {msg("updateDataModel", `{"surfaceId":"`+id+`","path":"/exam","value":"x"}`)},
		"model list":       {msg("updateDataModel", `{"surfaceId":"`+id+`","path":"/year","value":["2025"]}`)},
		"model whole":      {msg("updateDataModel", `{"surfaceId":"`+id+`","value":{"exam":[],"year":[],"index":""}}`)},
		"model empty path": {msg("updateDataModel", `{"surfaceId":"`+id+`","path":"","value":{"exam":["al"],"year":[],"index":""}}`)},
		"delete":           {msg("deleteSurface", `{"surfaceId":"`+id+`"}`)},
		"batch":            {msg("deleteSurface", `{"surfaceId":"`+id+`"}`), msg("updateDataModel", `{"surfaceId":"`+id+`","path":"/year","value":[]}`)},
	}
	for name, m := range good {
		if err := Validate(m); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	bad := map[string][]json.RawMessage{
		"unknown type":      {msg("patch", `{"surfaceId":"`+id+`"}`)},
		"extra key":         {msg("deleteSurface", `{"surfaceId":"`+id+`","x":1}`)},
		"bad surface id":    {msg("deleteSurface", `{"surfaceId":"nope"}`)},
		"mixed surfaces":    {msg("deleteSurface", `{"surfaceId":"`+id+`"}`), msg("deleteSurface", `{"surfaceId":"`+other+`"}`)},
		"v0.9 version":      {json.RawMessage(`{"version":"v0.9","deleteSurface":{"surfaceId":"` + id + `"}}`)},
		"extra message key": {json.RawMessage(`{"version":"1.0","x":1,"deleteSurface":{"surfaceId":"` + id + `"}}`)},
		"no components":     {msg("updateComponents", `{"surfaceId":"`+id+`","components":[]}`)},
		"dup component":     {msg("updateComponents", `{"surfaceId":"`+id+`","components":[`+text+`,`+text+`]}`)},
		"unknown component": {msg("updateComponents", `{"surfaceId":"`+id+`","components":[{"id":"a","component":"HTML"}]}`)},
		"bad component key": {msg("updateComponents", `{"surfaceId":"`+id+`","components":[{"id":"a","component":"Text","text":"x","onclick":"y"}]}`)},
		"root not column":   {msg("updateComponents", `{"surfaceId":"`+id+`","components":[{"id":"root","component":"Text","text":"x"}]}`)},
		"components key":    {msg("updateComponents", `{"surfaceId":"`+id+`","components":[`+text+`],"x":1}`)},
		"no value":          {msg("updateDataModel", `{"surfaceId":"`+id+`","path":"/a"}`)},
		"bad path":          {msg("updateDataModel", `{"surfaceId":"`+id+`","path":"/A/b","value":"x"}`)},
		"whole non-object":  {msg("updateDataModel", `{"surfaceId":"`+id+`","value":"x"}`)},
		"path object value": {msg("updateDataModel", `{"surfaceId":"`+id+`","path":"/a","value":{}}`)},
		"long string":       {msg("updateDataModel", `{"surfaceId":"`+id+`","path":"/a","value":"`+long+`"}`)},
		"long list item":    {msg("updateDataModel", `{"surfaceId":"`+id+`","path":"/a","value":["`+long+`"]}`)},
		"non-string list":   {msg("updateDataModel", `{"surfaceId":"`+id+`","path":"/a","value":[1]}`)},
		"mixed with create": {fixtureMessages(t, "spec_example.json")[0], msg("deleteSurface", `{"surfaceId":"`+id+`"}`)},
	}
	tooMany := make([]json.RawMessage, 21)
	for i := range tooMany {
		tooMany[i] = msg("deleteSurface", `{"surfaceId":"`+id+`"}`)
	}
	bad["21 messages"] = tooMany
	for name, m := range bad {
		if Validate(m) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestUpdateBuildersValidate(t *testing.T) {
	if _, err := UpdateComponents("bad"); err == nil {
		t.Error("bad surface id accepted")
	}
	if _, err := UpdateDataModel("exam_lookup_0123456789abcdef01234567", "/A", "x"); err == nil {
		t.Error("bad path accepted")
	}
	if _, err := DeleteSurface("x"); err == nil {
		t.Error("bad surface id accepted")
	}
}

func TestUpdateRoutingAndPathsAreNotFooledByText(t *testing.T) {
	id := "exam_lookup_0123456789abcdef01234567"
	text := Column("root", []string{"n"})
	note := Text("n", `Requested year "createSurface" is not offered`, "body")
	if _, err := UpdateComponents(id, text, note); err != nil {
		t.Fatalf("update whose text mentions createSurface must validate as an update: %v", err)
	}
	for _, path := range []string{"/index", "/constructor", "/__proto__"} {
		if _, err := UpdateDataModel(id, path, "x"); err == nil {
			t.Fatalf("path %s must be rejected", path)
		}
	}
	if _, err := UpdateDataModel(id, "", map[string]any{"exam": []string{}, "year": []string{}, "index": "x"}); err == nil {
		t.Fatal("whole-model update with a non-empty index must be rejected")
	}
}

func TestSensitiveValueSurfaceHoldsTheHandleNotTheValue(t *testing.T) {
	if _, err := SensitiveValue("912345678V", "Your NIC"); err == nil {
		t.Fatal("a raw value was accepted as a handle")
	}
	messages, err := SensitiveValue("⟦pii:nic:0123456789abcdef0123456789abcdef⟧", "Your NIC")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(messages[0], &m); err != nil {
		t.Fatal(err)
	}
	model := m["createSurface"].(map[string]any)["dataModel"].(map[string]any)
	if model["value"] != "" || !strings.Contains(string(messages[0]), `"text":{"@path":"/value"}`) {
		t.Fatalf("surface: %s", messages[0])
	}
}
