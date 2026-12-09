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
	cases := map[string][]json.RawMessage{
		"exam_choose_exam.json": ExamLookup("", "", "", exams, nil),
		"exam_choose_year.json": ExamLookup("ol", "", "", exams, years),
		"exam_ready.json":       ExamLookup("ol", "2025(2026)", "Requested year was not offered.", exams, years),
		"doenets_services.json": DoenetsServices(doenetsOptions()),
		"exam_result.json":      result,
	}
	for name, messages := range cases {
		if err := Validate(messages); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var pretty any
		_ = json.Unmarshal(messages[0], &pretty)
		encoded, _ := json.MarshalIndent([]any{pretty}, "", "  ")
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
