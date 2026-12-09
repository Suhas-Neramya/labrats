package a2ui

import (
	"encoding/json"
	"errors"
	"gov-ai/backend/internal/examoptions"
	"regexp"
)

// DoenetsServices builds the public Department of Examinations service browser
// form from generic Basic catalog choice options.
func DoenetsServices(options []any) []json.RawMessage {
	s, err := NewSurface("doenets_services")
	if err != nil {
		panic(err)
	}
	choices := make([]Option, 0, len(options))
	for _, item := range options {
		if m, ok := item.(map[string]string); ok {
			choices = append(choices, Option{Label: m["label"], Value: m["value"]})
		}
	}
	languages := []Option{{Label: "English", Value: "en"}, {Label: "සිංහල", Value: "si"}, {Label: "தமிழ்", Value: "ta"}}
	s.Add(
		Column("root", []string{"title", "description", "section", "language", "query", "continue"}),
		Heading("title", "Government services"),
		Text("description", "Selecting examination results opens the protected form. This browser reads official information only; external workflows are not submitted here.", "body"),
		ChoicePicker("section", "Government service", "/section", choices),
		ChoicePicker("language", "Language", "/language", languages),
		TextField("query", "Search official information (optional)", "/query"),
		Button("continue", "continue_label", "readDoenetsService", map[string]any{"section": Path("/section"), "query": Path("/query"), "language": Path("/language")}),
		Text("continue_label", "Continue", "body"),
	)
	s.Model = map[string]any{"section": []string{"news"}, "query": "", "language": []string{"en"}}
	return mustMessages(s)
}

// ExamLookup builds an A2UI form from public context already known by the caller.
// Unknown exam and year values remain empty; protected values never enter its model.
func ExamLookup(exam, year, notice string, options []examoptions.Exam, years []examoptions.Year) []json.RawMessage {
	s, err := NewSurface("exam_lookup")
	if err != nil {
		panic(err)
	}
	buildExamSurface(s, exam, year, notice, options, years)
	return mustMessages(s)
}

var examSurfaceIDPattern = regexp.MustCompile(`^exam_lookup_[0-9a-f]{24}$`)

// ValidExamSurfaceID reports whether id has the shape of an exam lookup surface id.
func ValidExamSurfaceID(id string) bool { return examSurfaceIDPattern.MatchString(id) }

// ExamLookupUpdate returns update messages that move the existing exam form
// surfaceID to the state ExamLookup would build. It does not write the /index model value, and
// leaves orphaned components for the client to prune.
func ExamLookupUpdate(surfaceID, exam, year, notice string, options []examoptions.Exam, years []examoptions.Year) ([]json.RawMessage, error) {
	if !ValidExamSurfaceID(surfaceID) {
		return nil, errors.New("a2ui: invalid exam form surface id")
	}
	s := &Surface{ID: surfaceID, Model: map[string]any{}}
	buildExamSurface(s, exam, year, notice, options, years)
	components, err := UpdateComponents(surfaceID, s.Components...)
	if err != nil {
		return nil, err
	}
	out := []json.RawMessage{components}
	for _, key := range []string{"exam", "year"} {
		message, err := UpdateDataModel(surfaceID, "/"+key, s.Model[key])
		if err != nil {
			return nil, err
		}
		out = append(out, message)
	}
	return out, nil
}

func buildExamSurface(s *Surface, exam, year, notice string, options []examoptions.Exam, years []examoptions.Year) {
	children := []string{"title"}
	s.Add(Heading("title", "Start an examination results lookup"))
	if notice != "" {
		children = append(children, "notice")
		s.Add(Text("notice", notice, "body"))
	}
	selected := func(value string) []string {
		if value == "" {
			return []string{}
		}
		return []string{value}
	}
	s.Model = map[string]any{"exam": selected(exam), "year": selected(year), "index": ""}
	choices := make([]Option, 0, len(options))
	for _, item := range options {
		choices = append(choices, Option{Label: item.Name, Value: item.ID})
	}
	children = append(children, "exam")
	s.Add(ChoicePicker("exam", "Examination", "/exam", choices, Required("/exam", "Choose an examination.")))
	if exam == "" {
		children = append(children, "prepare")
		s.Add(
			Button("prepare", "prepare_label", "prepareExamLookup", map[string]any{"exam": Path("/exam")}),
			Text("prepare_label", "Continue", "body"),
		)
	} else {
		yearChoices := make([]Option, 0, len(years))
		for _, item := range years {
			yearChoices = append(yearChoices, Option{Label: item.Label, Value: item.Value})
		}
		pattern, digits := `^\d{7}$`, "7"
		if exam == "ol" {
			pattern, digits = `^\d{8}$`, "8"
		}
		children = append(children, "year", "index_hint", "index", "submit")
		s.Add(
			ChoicePicker("year", "Year", "/year", yearChoices, Required("/year", "Choose an offered year.")),
			Text("index_hint", "Index numbers for this examination have "+digits+" digits.", "caption"),
			TextField("index", "Index number", "/index", Regex("/index", pattern, "Enter a valid index number.")),
			Button("submit", "submit_label", "submitExamLookup", map[string]any{"exam": Path("/exam"), "year": Path("/year"), "index": Path("/index")}),
			Text("submit_label", "Continue", "body"),
		)
	}
	s.Components = append([]Component{Column("root", children)}, s.Components...)
}

// mustMessages is for the built-in forms, whose shape is fixed in code.
// A validation failure here is a programming error, not a runtime condition.
func mustMessages(s *Surface) []json.RawMessage {
	messages, err := s.Messages()
	if err != nil {
		panic("a2ui: built-in form is invalid: " + err.Error())
	}
	return messages
}
