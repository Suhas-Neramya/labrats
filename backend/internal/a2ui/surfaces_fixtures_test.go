package a2ui

import (
	"encoding/json"
	"testing"

	"gov-ai/backend/internal/a2ui/surfacefix"
)

func TestChatSurfaceFixtures(t *testing.T) {
	const placeholder = "⟦pii:student_id:0123456789abcdef0123456789abcdef⟧"
	sensitive, err := SensitiveValue(placeholder, "Your student ID")
	if err != nil {
		t.Fatal(err)
	}
	ol := yearsOf("ol")
	chat := map[string]any{
		"exam_choose_exam": ExamLookup("", "", "", testExams, nil),
		"exam_choose_year": ExamLookup("al", "", "", testExams, yearsOf("al")),
		"exam_ready":       ExamLookup("ol", "2025(2026)", "The year you asked for is not offered.", testExams, ol),
		"sensitive_value":  sensitive,
	}
	surfacefix.Check(t, "chat_a2ui_", chat)

	base := ExamLookup("al", "2025", "", testExams, yearsOf("al"))
	var id struct {
		CreateSurface struct {
			SurfaceID string `json:"surfaceId"`
		} `json:"createSurface"`
	}
	if err := json.Unmarshal(base[0], &id); err != nil {
		t.Fatal(err)
	}
	switchExam, err := ExamLookupUpdate(id.CreateSurface.SurfaceID, "ol", "", "", testExams, ol)
	if err != nil {
		t.Fatal(err)
	}
	remove, err := DeleteSurface(id.CreateSurface.SurfaceID)
	if err != nil {
		t.Fatal(err)
	}
	surfacefix.Check(t, "chat-update_", map[string]any{
		"exam_switch": map[string]any{"base": base, "updates": switchExam},
		"delete":      map[string]any{"base": base, "updates": []json.RawMessage{remove}},
	})
}
