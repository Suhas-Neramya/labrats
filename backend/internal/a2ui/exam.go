package a2ui

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"gov-ai/backend/internal/examoptions"
)

const catalogID = "https://a2ui.org/specification/v0_9/catalogs/basic/catalog.json"

// DoenetsServices builds the public Department of Examinations service browser
// form from generic Basic catalog choice options.
func DoenetsServices(options []any) []json.RawMessage {
	var idBytes [12]byte
	if _, err := rand.Read(idBytes[:]); err != nil {
		panic("a2ui: secure surface id generation failed: " + err.Error())
	}
	surfaceID := "doenets_services_" + hex.EncodeToString(idBytes[:])
	messages := []any{
		map[string]any{"version": "v0.9.1", "createSurface": map[string]any{"surfaceId": surfaceID, "catalogId": catalogID}},
		map[string]any{"version": "v0.9.1", "updateComponents": map[string]any{"surfaceId": surfaceID, "components": []any{
			map[string]any{"id": "root", "component": "Column", "children": []string{"title", "description", "section_label", "section", "language_label", "language", "query_label", "query", "continue"}, "align": "stretch"},
			map[string]any{"id": "title", "component": "Text", "text": "Government services", "variant": "h3"},
			map[string]any{"id": "description", "component": "Text", "text": "Selecting examination results opens the protected form. This browser reads official information only; external workflows are not submitted here.", "variant": "body"},
			map[string]any{"id": "section_label", "component": "Text", "text": "Department service", "variant": "caption"},
			map[string]any{"id": "section", "component": "ChoicePicker", "variant": "mutuallyExclusive", "value": map[string]string{"path": "/section"}, "options": options},
			map[string]any{"id": "language_label", "component": "Text", "text": "Language", "variant": "caption"},
			map[string]any{"id": "language", "component": "ChoicePicker", "variant": "mutuallyExclusive", "options": []any{map[string]string{"label": "English", "value": "en"}, map[string]string{"label": "සිංහල", "value": "si"}, map[string]string{"label": "தமிழ்", "value": "ta"}}, "value": map[string]string{"path": "/language"}},
			map[string]any{"id": "query_label", "component": "Text", "text": "Search official information (optional)", "variant": "caption"},
			map[string]any{"id": "query", "component": "TextField", "label": "Search official information (optional)", "variant": "shortText", "value": map[string]string{"path": "/query"}},
			map[string]any{"id": "continue", "component": "Button", "child": "continue_label", "variant": "primary", "action": map[string]any{"event": map[string]any{"name": "readDoenetsService", "context": map[string]string{"surfaceId": surfaceID}}}},
			map[string]any{"id": "continue_label", "component": "Text", "text": "Continue", "variant": "body"},
		}}},
		map[string]any{"version": "v0.9.1", "updateDataModel": map[string]any{"surfaceId": surfaceID, "path": "/", "value": map[string]any{"section": "news", "query": "", "language": "en"}}},
	}
	return encodeMessages(messages)
}

// ExamLookup builds an A2UI form from public context already known by the caller.
// Unknown exam and year values remain empty; protected values never enter its model.
func ExamLookup(exam, year, notice string, options []examoptions.Exam, years []examoptions.Year) []json.RawMessage {
	var idBytes [12]byte
	if _, err := rand.Read(idBytes[:]); err != nil {
		panic("a2ui: secure surface id generation failed: " + err.Error())
	}
	surfaceID := "exam_lookup_" + hex.EncodeToString(idBytes[:])
	children := []string{"title"}
	components := []any{map[string]any{"id": "title", "component": "Text", "text": "Start an examination results lookup", "variant": "h3"}}
	if notice != "" {
		children = append(children, "notice")
		components = append(components, map[string]any{"id": "notice", "component": "Text", "text": notice, "variant": "body"})
	}
	if exam == "" {
		children = append(children, "exam", "prepare_label", "prepare")
		choices := make([]any, 0, len(options))
		for _, item := range options {
			choices = append(choices, map[string]string{"label": item.Name, "value": item.ID})
		}
		components = append(components, map[string]any{"id": "exam", "component": "ChoicePicker", "variant": "mutuallyExclusive", "options": choices, "value": map[string]string{"path": "/exam"}},
			map[string]any{"id": "prepare_label", "component": "Text", "text": "Continue", "variant": "body"},
			map[string]any{"id": "prepare", "component": "Button", "child": "prepare_label", "variant": "primary", "action": map[string]any{"event": map[string]any{"name": "prepareExamLookup", "context": map[string]string{"surfaceId": surfaceID}}}})
	} else {
		children = append(children, "exam_context")
		name := examLabel(exam)
		for _, item := range options {
			if item.ID == exam {
				name = item.Name
				break
			}
		}
		components = append(components, map[string]any{"id": "exam_context", "component": "Text", "text": "Examination: " + name, "variant": "body"})
		if year == "" {
			children = append(children, "year")
			choices := make([]any, 0, len(years))
			for _, item := range years {
				choices = append(choices, map[string]string{"label": item.Label, "value": item.Value})
			}
			components = append(components, map[string]any{"id": "year", "component": "ChoicePicker", "variant": "mutuallyExclusive", "options": choices, "value": map[string]string{"path": "/year"}})
		} else {
			children = append(children, "year_context")
			components = append(components, map[string]any{"id": "year_context", "component": "Text", "text": "Year: " + year, "variant": "body"})
		}
		children = append(children, "index")
		components = append(components, map[string]any{"id": "index", "component": "TextField", "label": "Index number", "variant": "shortText", "value": map[string]string{"path": "/indexNumber"}})
		children = append(children, "submit_label", "submit")
		components = append(components, map[string]any{"id": "submit_label", "component": "Text", "text": "Continue", "variant": "body"},
			map[string]any{"id": "submit", "component": "Button", "child": "submit_label", "variant": "primary", "action": map[string]any{"event": map[string]any{"name": "submitExamLookup", "context": map[string]string{"surfaceId": surfaceID}}}})
	}
	components = append([]any{map[string]any{"id": "root", "component": "Column", "children": children, "align": "stretch"}}, components...)
	messages := []any{
		map[string]any{"version": "v0.9.1", "createSurface": map[string]any{"surfaceId": surfaceID, "catalogId": catalogID}},
		map[string]any{"version": "v0.9.1", "updateComponents": map[string]any{"surfaceId": surfaceID, "components": components}},
		map[string]any{"version": "v0.9.1", "updateDataModel": map[string]any{"surfaceId": surfaceID, "path": "/", "value": map[string]any{"exam": exam, "year": year}}},
	}
	return encodeMessages(messages)
}

func examLabel(exam string) string {
	switch exam {
	case "al":
		return "G.C.E. Advanced Level"
	case "ol":
		return "G.C.E. Ordinary Level"
	default:
		return "Grade 5 Scholarship"
	}
}

func encodeMessages(messages []any) []json.RawMessage {
	out := make([]json.RawMessage, 0, len(messages))
	for _, message := range messages {
		encoded, err := json.Marshal(message)
		if err != nil {
			panic("a2ui: encode built-in form: " + err.Error())
		}
		out = append(out, encoded)
	}
	return out
}
