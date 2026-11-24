package services

import "testing"

func TestExamGuides(t *testing.T) {
	for _, exam := range Exams() {
		guide, err := ExamGuide(exam.ID)
		if err != nil || guide.URL != "" || guide.Status != "interactive_lookup_available" || len(guide.Steps) != 4 {
			t.Fatalf("invalid lookup guide: %+v %v", guide, err)
		}
	}
	if _, err := ExamGuide("https://attacker.example"); err == nil {
		t.Fatal("unsupported exam accepted")
	}
}
