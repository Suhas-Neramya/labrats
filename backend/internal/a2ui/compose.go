package a2ui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Agent-composed result layouts.
//
// The agent sends a component tree for an examination result before any result
// exists. It knows only the shape of the data (ResultSchema), never a value.
// The tree is checked here, kept on the server, and bound to the verified
// result when the lookup completes. Bindings are the only way a private value
// can appear: literal text is limited to short labels.

const (
	maxLayoutComponents = 60
	maxLayoutDepth      = 8
	maxLayoutLiteral    = 60
	maxLayoutBytes      = 16 << 10
)

// Result data paths a composed layout may bind. Items of /result/subjects are
// bound with the relative paths in itemPaths.
var (
	resultPaths = map[string]bool{"/result/exam": true, "/result/year": true, "/result/name": true, "/result/details": true}
	listPath    = "/result/subjects"
	itemPaths   = map[string]bool{"subject": true, "grade": true}
	digitRun    = regexp.MustCompile(`[0-9]{5,}`)
)

// ResultSchema describes the shape of an examination result for the agent:
// paths, types and meanings, never values.
func ResultSchema() map[string]any {
	return map[string]any{
		"kind": "exam_result",
		"paths": []map[string]string{
			{"path": "/result/exam", "type": "string", "meaning": "Examination name, e.g. G.C.E. Advanced Level"},
			{"path": "/result/year", "type": "string", "meaning": "Official year label, copied exactly, e.g. 2025(2026)"},
			{"path": "/result/name", "type": "string", "meaning": "Candidate name; may be empty"},
			{"path": "/result/details", "type": "string", "meaning": "Extra official note such as ranks or Z-score as one text; may be empty"},
			{"path": "/result/subjects", "type": "list", "meaning": "One item per subject; use only as a List template path with children {componentId, path}"},
			{"path": "subject", "type": "string", "meaning": "Relative to a /result/subjects item: subject name"},
			{"path": "grade", "type": "string", "meaning": "Relative to a /result/subjects item: grade"},
		},
		"components": map[string]string{
			"Column":  "children: [ids]; optional align, justify",
			"Row":     "children: [ids]; optional align, justify",
			"Card":    "child: id",
			"List":    "children: [ids] or {componentId, path: \"/result/subjects\"}; optional direction (vertical|horizontal)",
			"Divider": "optional axis",
			"Text":    "text: short label (max 60 characters) or {\"@path\": ...}; variant body|caption; a label starting with \"### \" is a heading",
		},
		"rules": "Flat component list, root is a Column with id \"root\". At most 60 components, depth 8. Private values only through bindings; never write a value, name or grade as literal text.",
	}
}

var (
	layoutKeys = map[string][]string{
		"Column":  {"id", "component", "children", "align"},
		"Row":     {"id", "component", "children", "justify"},
		"Card":    {"id", "component", "child"},
		"List":    {"id", "component", "children", "direction"},
		"Divider": {"id", "component", "axis"},
		"Text":    {"id", "component", "text", "variant"},
	}
	layoutEnums = map[string][]string{
		"align":     {"start", "center", "end"},
		"justify":   {"start", "spaceBetween"},
		"direction": {"vertical", "horizontal"},
		"axis":      {"horizontal", "vertical"},
		"variant":   {"body", "caption"},
	}
)

// Layout is a validated agent-composed result layout, ready to bind.
type Layout struct{ components []Component }

// ParseLayout validates an agent-supplied tree: {"components": [...]}.
// Any failure returns an error and no layout.
func ParseLayout(raw []byte) (*Layout, error) {
	if len(raw) == 0 || len(raw) > maxLayoutBytes {
		return nil, errors.New("layout is empty or too large")
	}
	var in struct {
		Components []Component `json:"components"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || dec.More() {
		return nil, errors.New("layout must be {\"components\": [...]}")
	}
	if len(in.Components) == 0 || len(in.Components) > maxLayoutComponents {
		return nil, fmt.Errorf("layout needs between 1 and %d components", maxLayoutComponents)
	}
	byID := map[string]Component{}
	for _, c := range in.Components {
		id, _ := c["id"].(string)
		kind, _ := c["component"].(string)
		allowed, ok := layoutKeys[kind]
		if !idPattern.MatchString(id) || !ok || byID[id] != nil {
			return nil, fmt.Errorf("invalid, duplicate or unsupported component %q (%s)", id, kind)
		}
		for key, value := range c {
			if !contains(allowed, key) {
				return nil, fmt.Errorf("component %q: key %q is not allowed", id, key)
			}
			if enum, ok := layoutEnums[key]; ok {
				if s, _ := value.(string); !contains(enum, s) {
					return nil, fmt.Errorf("component %q: %q must be one of %v", id, key, enum)
				}
			}
		}
		byID[id] = c
	}
	root := byID["root"]
	if root == nil || root["component"] != "Column" {
		return nil, errors.New("layout needs a Column with id root")
	}
	visited := map[string]bool{}
	var visit func(id string, depth int, inItem bool) error
	visit = func(id string, depth int, inItem bool) error {
		c := byID[id]
		if c == nil || visited[id] || depth > maxLayoutDepth {
			return fmt.Errorf("component %q is missing, shared, cyclic or too deep", id)
		}
		visited[id] = true
		switch c["component"] {
		case "Text":
			return checkText(id, c["text"], inItem)
		case "Card":
			child, _ := c["child"].(string)
			return visit(child, depth+1, inItem)
		case "Column", "Row", "List":
			switch children := c["children"].(type) {
			case []any:
				if len(children) > maxLayoutComponents {
					return fmt.Errorf("component %q has too many children", id)
				}
				for _, ch := range children {
					name, ok := ch.(string)
					if !ok {
						return fmt.Errorf("component %q has a non-id child", id)
					}
					if err := visit(name, depth+1, inItem); err != nil {
						return err
					}
				}
			case map[string]any:
				itemID, _ := children["componentId"].(string)
				path, _ := children["path"].(string)
				if c["component"] != "List" || len(children) != 2 || path != listPath || inItem {
					return fmt.Errorf("component %q: only a List may template over %s, once", id, listPath)
				}
				return visit(itemID, depth+1, true)
			default:
				return fmt.Errorf("component %q needs children", id)
			}
		}
		return nil
	}
	if err := visit("root", 1, false); err != nil {
		return nil, err
	}
	if len(visited) != len(byID) {
		return nil, errors.New("layout has components unreachable from root")
	}
	return &Layout{components: in.Components}, nil
}

func checkText(id string, text any, inItem bool) error {
	switch v := text.(type) {
	case string:
		lower := strings.ToLower(v)
		if v == "" || utf8.RuneCountInString(v) > maxLayoutLiteral || digitRun.MatchString(v) || strings.Contains(lower, "://") || strings.Contains(lower, "www.") || strings.Contains(v, "@") {
			return fmt.Errorf("text %q: literal text must be a label of 1-%d characters without long digit runs or links; bind values instead", id, maxLayoutLiteral)
		}
	case map[string]any:
		path, _ := v["@path"].(string)
		if len(v) != 1 || !(resultPaths[path] || (inItem && itemPaths[path])) {
			return fmt.Errorf("text %q: binding is not a known result path", id)
		}
	default:
		return fmt.Errorf("text %q needs a label or a binding", id)
	}
	return nil
}

// Bind produces the createSurface message for data: the layout's components
// plus a data model holding the verified result. The surface is validated by
// Validate before it is returned. A literal that repeats a private value is
// refused, so a layout cannot smuggle a guessed value past the label rule.
func (l *Layout) Bind(data ResultData) ([]json.RawMessage, error) {
	if l == nil {
		return nil, errors.New("no layout")
	}
	if data.Exam == "" || data.Year == "" || len(data.Subjects) > maxResultSubjects {
		return nil, errors.New("exam result is missing examination or year or has too many subjects")
	}
	subjects := make([]map[string]any, 0, len(data.Subjects))
	private := []string{data.CandidateName, data.Details}
	for _, s := range data.Subjects {
		subjects = append(subjects, map[string]any{"subject": s.Subject, "grade": s.Grade})
		private = append(private, s.Subject)
	}
	for _, c := range l.components {
		if text, ok := c["text"].(string); ok {
			for _, value := range private {
				if repeatsValue(text, value) {
					return nil, errors.New("layout text repeats a result value")
				}
			}
		}
	}
	s, err := NewSurface("exam_result")
	if err != nil {
		return nil, err
	}
	for _, text := range []string{data.Exam, data.Year, data.CandidateName, data.Details} {
		if len(text) > maxResultTextBytes {
			return nil, errors.New("exam result text exceeds A2UI text limit")
		}
	}
	s.Model = map[string]any{"result": map[string]any{
		"exam": data.Exam, "year": data.Year, "name": data.CandidateName, "details": data.Details, "subjects": subjects,
	}}
	for _, c := range l.components {
		copied := Component{}
		for key, value := range c {
			copied[key] = value
		}
		if copied["component"] == "Text" && copied["variant"] == nil {
			copied["variant"] = "body"
		}
		s.Components = append(s.Components, copied)
	}
	return s.Messages()
}

// repeatsValue reports whether text contains value as a whole word, ignoring
// case. It is Unicode aware so Sinhala and Tamil values are caught too.
func repeatsValue(text, value string) bool {
	if len(value) < 3 {
		return false
	}
	text, value = strings.ToLower(text), strings.ToLower(value)
	for from := 0; ; {
		i := strings.Index(text[from:], value)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(value)
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if !isWordRune(before, start == 0) && !isWordRune(after, end == len(text)) {
			return true
		}
		from = start + 1
	}
}

func isWordRune(r rune, edge bool) bool {
	return !edge && (unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r))
}

// MarshalJSON writes the layout as {"components": [...]}, the form ParseLayout reads.
func (l *Layout) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{"components": l.components})
}

// UnmarshalJSON validates what it reads, so a stored layout is never trusted blindly.
func (l *Layout) UnmarshalJSON(raw []byte) error {
	parsed, err := ParseLayout(raw)
	if err != nil {
		return err
	}
	*l = *parsed
	return nil
}
