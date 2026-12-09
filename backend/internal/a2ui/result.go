package a2ui

import (
	"encoding/json"
	"errors"
	"strconv"
)

// ResultData contains only verified, displayable examination result fields.
// It deliberately does not depend on the lookup package.
type ResultData struct {
	Exam          string
	Year          string
	CandidateName string
	Subjects      []ResultSubject
	Details       string
}

type ResultSubject struct {
	Subject string
	Grade   string
}

const (
	// Keep these limits aligned with the frontend's reliable validation budget.
	maxResultSubjects   = 50
	maxResultComponents = 200
	maxResultTextBytes  = 4000
)

// ExamResult builds a read-only A2UI v1.0 surface for verified result data.
// It accepts at most 50 subjects, 200 components, 4,000 bytes per text value,
// and 128 KiB for the serialized surface. An error means callers
// should preserve the ordinary result response and omit the optional surface.
func ExamResult(data ResultData) ([]json.RawMessage, error) {
	if data.Exam == "" || data.Year == "" {
		return nil, errors.New("exam result is missing examination or year")
	}
	if len(data.Exam) > maxResultTextBytes || len(data.Year) > maxResultTextBytes {
		return nil, errors.New("exam result text exceeds A2UI text limit")
	}
	if len(data.Subjects) > maxResultSubjects {
		return nil, errors.New("exam result exceeds A2UI subject limit")
	}
	s, err := NewSurface("exam_result")
	if err != nil {
		return nil, err
	}
	children := []string{"title", "exam", "year"}
	s.Add(
		Heading("title", "Examination results"),
		Text("exam", data.Exam, "body"),
		Text("year", data.Year, "body"),
	)
	if data.CandidateName != "" {
		if len(data.CandidateName) > maxResultTextBytes {
			return nil, errors.New("exam result text exceeds A2UI text limit")
		}
		children = append(children, "candidate_name")
		s.Add(Text("candidate_name", data.CandidateName, "body"))
	}
	for i, subject := range data.Subjects {
		if len(subject.Subject) > maxResultTextBytes || len(subject.Grade) > maxResultTextBytes {
			return nil, errors.New("exam result text exceeds A2UI text limit")
		}
		n := strconv.Itoa(i)
		children = append(children, "subject_row_"+n)
		s.Add(
			Row("subject_row_"+n, []string{"subject_" + n, "grade_" + n}),
			Text("subject_"+n, subject.Subject, "body"),
			Text("grade_"+n, subject.Grade, "body"),
		)
	}
	if data.Details != "" {
		if len(data.Details) > maxResultTextBytes {
			return nil, errors.New("exam result text exceeds A2UI text limit")
		}
		children = append(children, "details")
		s.Add(Text("details", data.Details, "caption"))
	}
	if len(s.Components)+1 > maxResultComponents {
		return nil, errors.New("exam result exceeds A2UI component limit")
	}
	s.Components = append([]Component{Column("root", children)}, s.Components...)
	for _, component := range s.Components {
		switch component["component"] {
		case "Column", "Row", "Text":
		default:
			return nil, errors.New("exam result surface must be read-only")
		}
	}
	return s.Messages()
}
