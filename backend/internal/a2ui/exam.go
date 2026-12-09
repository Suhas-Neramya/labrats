package a2ui

import (
	"encoding/json"
	"gov-ai/backend/internal/examoptions"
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
	s.Model = map[string]any{"exam": selected(exam), "year": selected(year)}
	if exam == "" {
		choices := make([]Option, 0, len(options))
		for _, item := range options {
			choices = append(choices, Option{Label: item.Name, Value: item.ID})
		}
		children = append(children, "exam", "prepare")
		s.Add(
			ChoicePicker("exam", "Examination", "/exam", choices, Required("/exam", "Choose an examination.")),
			Button("prepare", "prepare_label", "prepareExamLookup", map[string]any{"exam": Path("/exam")}),
			Text("prepare_label", "Continue", "body"),
		)
	} else {
		name := examLabel(exam)
		for _, item := range options {
			if item.ID == exam {
				name = item.Name
				break
			}
		}
		children = append(children, "exam_context")
		s.Add(Text("exam_context", "Examination: "+name, "body"))
		if year == "" {
			choices := make([]Option, 0, len(years))
			for _, item := range years {
				choices = append(choices, Option{Label: item.Label, Value: item.Value})
			}
			children = append(children, "year")
			s.Add(ChoicePicker("year", "Year", "/year", choices, Required("/year", "Choose an offered year.")))
		} else {
			children = append(children, "year_context")
			s.Add(Text("year_context", "Year: "+year, "body"))
		}
		pattern := `^\d{7}$`
		if exam == "ol" {
			pattern = `^\d{8}$`
		}
		s.Model["indexNumber"] = ""
		children = append(children, "index", "submit")
		s.Add(
			TextField("index", "Index number", "/indexNumber", Regex("/indexNumber", pattern, "Enter a valid index number.")),
			Button("submit", "submit_label", "submitExamLookup", map[string]any{"exam": Path("/exam"), "year": Path("/year"), "indexNumber": Path("/indexNumber")}),
			Text("submit_label", "Continue", "body"),
		)
	}
	s.Components = append([]Component{Column("root", children)}, s.Components...)
	return mustMessages(s)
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

// mustMessages is for the built-in forms, whose shape is fixed in code.
// A validation failure here is a programming error, not a runtime condition.
func mustMessages(s *Surface) []json.RawMessage {
	messages, err := s.Messages()
	if err != nil {
		panic("a2ui: built-in form is invalid: " + err.Error())
	}
	return messages
}
