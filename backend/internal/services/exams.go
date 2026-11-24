package services

import (
	"errors"
	"strings"
)

type Exam struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func Exams() []Exam {
	return []Exam{{"al", "G.C.E. Advanced Level"}, {"ol", "G.C.E. Ordinary Level"}, {"scholarship", "Grade 5 Scholarship"}}
}

type Guide struct {
	Status string   `json:"status"`
	Exam   string   `json:"exam"`
	URL    string   `json:"url,omitempty"`
	Steps  []string `json:"steps"`
	Notice string   `json:"notice"`
}

func ExamGuide(id string) (Guide, error) {
	for _, exam := range Exams() {
		if exam.ID == strings.ToLower(strings.TrimSpace(id)) {
			return Guide{Status: "interactive_lookup_available", Exam: exam.Name,
				Steps:  []string{"Select the examination and available year in chat.", "Enter your index number in chat to start a lookup on the official portal.", "Complete any human verification in the chat window.", "Review the result returned by the Department of Examinations."},
				Notice: "Your index number is sent to the configured AI provider and official results portal. No result is available until the official portal returns it."}, nil
		}
	}
	return Guide{}, errors.New("choose al, ol, or scholarship")
}
