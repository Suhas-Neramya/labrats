package a2ui

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
)

const resultSurfaceCatalogID = "https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json"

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
	maxResultSurface    = 128 << 10
)

// ExamResult builds a read-only A2UI v0.9.1 surface for verified result data.
// It accepts at most 50 subjects, 200 components, 4,000 bytes per text value,
// and 128 KiB across all three serialized messages. An error means callers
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
	children := []string{"title", "exam", "year"}
	components := []any{
		map[string]any{"id": "root", "component": "Column", "children": children, "align": "stretch"},
		map[string]any{"id": "title", "component": "Text", "text": "Examination results", "variant": "h3"},
		map[string]any{"id": "exam", "component": "Text", "text": data.Exam, "variant": "body"},
		map[string]any{"id": "year", "component": "Text", "text": data.Year, "variant": "body"},
	}
	addText := func(id, value, variant string) error {
		if len(value) > maxResultTextBytes {
			return errors.New("exam result text exceeds A2UI text limit")
		}
		components = append(components, map[string]any{"id": id, "component": "Text", "text": value, "variant": variant})
		return nil
	}
	if data.CandidateName != "" {
		children = append(children, "candidate_name")
		if err := addText("candidate_name", data.CandidateName, "body"); err != nil {
			return nil, err
		}
	}
	for i, subject := range data.Subjects {
		if len(subject.Subject) > maxResultTextBytes || len(subject.Grade) > maxResultTextBytes {
			return nil, errors.New("exam result text exceeds A2UI text limit")
		}
		rowID := "subject_row_" + strconv.Itoa(i)
		subjectID := "subject_" + strconv.Itoa(i)
		gradeID := "grade_" + strconv.Itoa(i)
		children = append(children, rowID)
		components = append(components,
			map[string]any{"id": rowID, "component": "Row", "children": []string{subjectID, gradeID}, "align": "stretch"},
			map[string]any{"id": subjectID, "component": "Text", "text": subject.Subject, "variant": "body"},
			map[string]any{"id": gradeID, "component": "Text", "text": subject.Grade, "variant": "body"},
		)
	}
	if data.Details != "" {
		children = append(children, "details")
		if err := addText("details", data.Details, "caption"); err != nil {
			return nil, err
		}
	}
	if len(components) > maxResultComponents {
		return nil, errors.New("exam result exceeds A2UI component limit")
	}
	// Replace the root after children have been assembled.
	components[0] = map[string]any{"id": "root", "component": "Column", "children": children, "align": "stretch"}
	var idBytes [12]byte
	if _, err := rand.Read(idBytes[:]); err != nil {
		return nil, errors.New("a2ui: secure surface id generation failed")
	}
	surfaceID := "exam_result_" + hex.EncodeToString(idBytes[:])
	messages := []any{
		map[string]any{"version": "v0.9.1", "createSurface": map[string]any{"surfaceId": surfaceID, "catalogId": resultSurfaceCatalogID}},
		map[string]any{"version": "v0.9.1", "updateComponents": map[string]any{"surfaceId": surfaceID, "components": components}},
		map[string]any{"version": "v0.9.1", "updateDataModel": map[string]any{"surfaceId": surfaceID, "path": "/", "value": map[string]any{}}},
	}
	out := make([]json.RawMessage, 0, len(messages))
	total := 0
	for _, message := range messages {
		encoded, err := json.Marshal(message)
		if err != nil {
			return nil, err
		}
		total += len(encoded)
		if total > maxResultSurface {
			return nil, errors.New("exam result exceeds A2UI surface size limit")
		}
		out = append(out, encoded)
	}
	return out, nil
}
