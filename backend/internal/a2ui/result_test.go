package a2ui

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

func TestExamResultProducesBoundedReadOnlySurface(t *testing.T) {
	messages, err := ExamResult(ResultData{
		Exam: "G.C.E. Advanced Level", Year: "2025", CandidateName: `A "quoted" <name>`,
		Subjects: []ResultSubject{{Subject: "Physics", Grade: "A"}, {Subject: "Common General Test", Grade: "057"}},
		Details:  "District rank: 12",
	})
	if err != nil || len(messages) != 3 {
		t.Fatalf("messages=%d err=%v", len(messages), err)
	}
	var create map[string]any
	if err := json.Unmarshal(messages[0], &create); err != nil {
		t.Fatal(err)
	}
	if create["version"] != "v0.9.1" {
		t.Fatalf("version=%v", create["version"])
	}
	created := create["createSurface"].(map[string]any)
	if !regexp.MustCompile(`^exam_result_[0-9a-f]{24}$`).MatchString(created["surfaceId"].(string)) || created["catalogId"] != resultSurfaceCatalogID {
		t.Fatalf("unexpected surface: %#v", created)
	}
	var update, model map[string]any
	if err := json.Unmarshal(messages[1], &update); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(messages[2], &model); err != nil {
		t.Fatal(err)
	}
	components := update["updateComponents"].(map[string]any)["components"].([]any)
	allowed := map[string]bool{"Column": true, "Row": true, "Text": true}
	texts := map[string]bool{}
	rows := 0
	for i, raw := range components {
		item := raw.(map[string]any)
		if !allowed[item["component"].(string)] {
			t.Fatalf("disallowed component: %#v", item)
		}
		if item["component"] == "Text" {
			texts[item["text"].(string)] = true
		}
		if item["component"] == "Row" {
			rows++
			if len(item["children"].([]any)) != 2 {
				t.Fatalf("row should contain subject and grade text: %#v", item)
			}
		}
		if i == 0 && (item["component"] != "Column" || item["align"] != "stretch") {
			t.Fatalf("invalid root: %#v", item)
		}
	}
	if rows != 2 || !texts["Examination results"] || !texts["G.C.E. Advanced Level"] || !texts["2025"] || !texts[`A "quoted" <name>`] || !texts["Physics"] || !texts["057"] || !texts["District rank: 12"] {
		t.Fatalf("missing result text or rows: %#v", texts)
	}
	if !strings.Contains(string(messages[1]), `A \"quoted\"`) || !strings.Contains(string(messages[1]), `\u003cname\u003e`) {
		t.Fatalf("candidate text not correctly JSON escaped: %s", messages[1])
	}
	if len(model) != 2 || model["version"] != "v0.9.1" || model["updateDataModel"].(map[string]any)["path"] != "/" || len(model["updateDataModel"].(map[string]any)["value"].(map[string]any)) != 0 {
		t.Fatalf("unexpected data model: %#v", model)
	}
	for _, message := range messages {
		if strings.Contains(strings.ToLower(string(message)), "action") || strings.Contains(strings.ToLower(string(message)), "binding") || strings.Contains(strings.ToLower(string(message)), "indexnumber") {
			t.Fatalf("surface contains action, binding, or private input: %s", message)
		}
	}
}

func TestExamResultOmitsOversizedSurface(t *testing.T) {
	tooMany := make([]ResultSubject, maxResultSubjects+1)
	if messages, err := ExamResult(ResultData{Subjects: tooMany}); err == nil || messages != nil {
		t.Fatalf("oversized subject list returned messages=%d err=%v", len(messages), err)
	}
	if messages, err := ExamResult(ResultData{Details: strings.Repeat("x", maxResultTextBytes+1)}); err == nil || messages != nil {
		t.Fatalf("oversized text returned messages=%d err=%v", len(messages), err)
	}
	longSubjects := make([]ResultSubject, maxResultSubjects)
	for i := range longSubjects {
		longSubjects[i] = ResultSubject{Subject: strings.Repeat("s", maxResultTextBytes), Grade: strings.Repeat("g", maxResultTextBytes)}
	}
	if messages, err := ExamResult(ResultData{Subjects: longSubjects}); err == nil || messages != nil {
		t.Fatalf("oversized serialized surface returned messages=%d err=%v", len(messages), err)
	}
}
