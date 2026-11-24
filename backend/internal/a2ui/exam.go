package a2ui

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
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

// ExamLookup returns a v0.9.1 A2UI surface using only components and bindings
// from the official Basic catalog. The client implements a smaller allowlist.
func ExamLookup() []json.RawMessage {
	var idBytes [12]byte
	if _, err := rand.Read(idBytes[:]); err != nil {
		panic("a2ui: secure surface id generation failed: " + err.Error())
	}
	surfaceID := "exam_lookup_" + hex.EncodeToString(idBytes[:])
	messages := []any{
		map[string]any{"version": "v0.9.1", "createSurface": map[string]any{"surfaceId": surfaceID, "catalogId": catalogID}},
		map[string]any{"version": "v0.9.1", "updateComponents": map[string]any{"surfaceId": surfaceID, "components": []any{
			map[string]any{"id": "root", "component": "Column", "children": []string{"title", "exam_label", "exam", "year_label", "year", "index_label", "index", "submit_label", "submit"}, "align": "stretch"},
			map[string]any{"id": "title", "component": "Text", "text": "Start an examination results lookup", "variant": "h3"},
			map[string]any{"id": "exam_label", "component": "Text", "text": "Examination", "variant": "caption"},
			map[string]any{"id": "exam", "component": "ChoicePicker", "variant": "mutuallyExclusive", "options": []any{
				map[string]string{"label": "G.C.E. Advanced Level", "value": "al"},
				map[string]string{"label": "G.C.E. Ordinary Level", "value": "ol"},
				map[string]string{"label": "Grade 5 Scholarship", "value": "scholarship"},
			}, "value": map[string]string{"path": "/exam"}},
			map[string]any{"id": "year_label", "component": "Text", "text": "Year", "variant": "caption"},
			map[string]any{"id": "year", "component": "TextField", "label": "Year", "variant": "shortText", "value": map[string]string{"path": "/year"}},
			map[string]any{"id": "index_label", "component": "Text", "text": "Index number", "variant": "caption"},
			map[string]any{"id": "index", "component": "TextField", "label": "Index number", "variant": "shortText", "value": map[string]string{"path": "/indexNumber"}},
			map[string]any{"id": "submit_label", "component": "Text", "text": "Continue", "variant": "body"},
			map[string]any{"id": "submit", "component": "Button", "child": "submit_label", "variant": "primary", "action": map[string]any{"event": map[string]any{"name": "submitExamLookup", "context": map[string]string{"surfaceId": surfaceID}}}},
		}}},
		map[string]any{"version": "v0.9.1", "updateDataModel": map[string]any{"surfaceId": surfaceID, "path": "/", "value": map[string]any{"exam": "al", "year": ""}}},
	}
	return encodeMessages(messages)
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
