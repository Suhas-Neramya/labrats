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
	if err != nil || len(messages) != 1 {
		t.Fatalf("messages=%d err=%v", len(messages), err)
	}
	var message struct {
		Version       string `json:"version"`
		CreateSurface struct {
			SurfaceID  string           `json:"surfaceId"`
			CatalogID  string           `json:"catalogId"`
			DataModel  map[string]any   `json:"dataModel"`
			Components []map[string]any `json:"components"`
		} `json:"createSurface"`
	}
	if err := json.Unmarshal(messages[0], &message); err != nil {
		t.Fatal(err)
	}
	created := message.CreateSurface
	if message.Version != "1.0" || created.CatalogID != CatalogID || !regexp.MustCompile(`^exam_result_[0-9a-f]{24}$`).MatchString(created.SurfaceID) || len(created.DataModel) != 0 {
		t.Fatalf("unexpected surface: %+v", message)
	}
	allowed := map[string]bool{"Column": true, "Row": true, "Text": true}
	texts := map[string]bool{}
	rows := 0
	for _, item := range created.Components {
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
	}
	if rows != 2 || !texts["### Examination results"] || !texts["G.C.E. Advanced Level"] || !texts["2025"] || !texts[`A "quoted" <name>`] || !texts["Physics"] || !texts["057"] || !texts["District rank: 12"] {
		t.Fatalf("missing result text or rows: %#v", texts)
	}
	if !strings.Contains(string(messages[0]), `A \"quoted\"`) || !strings.Contains(string(messages[0]), `\u003cname\u003e`) {
		t.Fatalf("candidate text not correctly JSON escaped: %s", messages[0])
	}
	lowered := strings.ToLower(string(messages[0]))
	if strings.Contains(lowered, "action") || strings.Contains(lowered, "@path") || strings.Contains(lowered, "indexnumber") {
		t.Fatalf("surface contains action, binding, or private input: %s", messages[0])
	}
}

func TestExamResultOmitsOversizedSurface(t *testing.T) {
	tooMany := make([]ResultSubject, maxResultSubjects+1)
	if messages, err := ExamResult(ResultData{Subjects: tooMany}); err == nil || messages != nil {
		t.Fatalf("oversized subject list returned messages=%d err=%v", len(messages), err)
	}
	if messages, err := ExamResult(ResultData{Exam: "x", Year: "y", Details: strings.Repeat("x", maxResultTextBytes+1)}); err == nil || messages != nil {
		t.Fatalf("oversized text returned messages=%d err=%v", len(messages), err)
	}
	longSubjects := make([]ResultSubject, maxResultSubjects)
	for i := range longSubjects {
		longSubjects[i] = ResultSubject{Subject: strings.Repeat("s", maxResultTextBytes), Grade: strings.Repeat("g", maxResultTextBytes)}
	}
	if messages, err := ExamResult(ResultData{Exam: "x", Year: "y", Subjects: longSubjects}); err == nil || messages != nil {
		t.Fatalf("oversized serialized surface returned messages=%d err=%v", len(messages), err)
	}
}
