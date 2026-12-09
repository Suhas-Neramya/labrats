package a2ui

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"

	"gov-ai/backend/internal/connectors/contract"
)

const (
	// ProtectedKeyword is the schema extension that marks a protected field.
	ProtectedKeyword = "x-govai-protected"
	// StepsKeyword lists the steps of a multi-step tool: [{"title": "...", "fields": ["a", "b"]}].
	StepsKeyword = "x-govai-steps"

	maxFormFields = 20
)

var (
	flagGroup        = regexp.MustCompile(`\(\?[^:]`)
	toolNamePattern  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	fieldNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,40}$`)
)

// ToolLookup finds the tools a form may be built for or submitted to. The
// source decides which tools are allowed; a tool it does not return has no form.
type ToolLookup interface {
	Tool(name string) (contract.Tool, bool)
}

// Outcome is the part of a tool's result Data that forms read. Summary is a
// status line safe for the agent; A2UI is a private result surface for the UI
// only. LookupID names a lookup the user continues in the app. Any other field
// of Data is ignored here.
type Outcome struct {
	Summary  string            `json:"summary,omitempty"`
	A2UI     []json.RawMessage `json:"a2ui,omitempty"`
	LookupID string            `json:"lookupId,omitempty"`
}

// OutcomeOf reads the Outcome out of a tool result's Data.
func OutcomeOf(data any) Outcome {
	var out Outcome
	if raw, err := json.Marshal(data); err == nil {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

// FormStep is one surface of a form. Single-step tools have exactly one.
type FormStep struct {
	Title   string
	Fields  []string // property names asked on this step
	Surface []json.RawMessage
}

// field is a schema property the builder can render.
type field struct {
	name     string
	schema   *jsonschema.Schema
	required bool
}

// FormFromTool turns a tool's input schema into one A2UI v1.0 surface per step.
// prefill holds the values the agent passed; they are already masked, and
// values for protected fields are never copied into the surface. The
// language is accepted for the contract and only English labels exist so far:
// Sinhala and Tamil wait for a fluent speaker (frontend/AGENTS.md).
//
// The builder fails closed on field types, enums, patterns, lengths, protection
// and step declarations it cannot render safely. Other keywords are not drawn;
// the server still enforces the full schema on submit. Marking a field
// x-govai-protected is the schema author's job: unmarked values are copied.
func FormFromTool(tool contract.Tool, prefill map[string]any, lang string) ([]FormStep, error) {
	if !toolNamePattern.MatchString(tool.Name) {
		return nil, errors.New("a2ui: tool name is not valid for a form")
	}
	if !slices.Contains([]string{"", "en", "si", "ta"}, lang) {
		return nil, errors.New("a2ui: unsupported language")
	}
	fields, err := formFields(tool.InputSchema)
	if err != nil {
		return nil, err
	}
	groups, titles, err := stepGroups(tool.InputSchema, fields)
	if err != nil {
		return nil, err
	}
	steps := make([]FormStep, 0, len(groups))
	for i, group := range groups {
		last := i == len(groups)-1
		s := &Surface{ID: FormSurfaceID(tool.Name, i), Model: map[string]any{}}
		buildStep(s, tool, group, titles[i], last, prefill)
		surface, err := s.Messages()
		if err != nil {
			return nil, err
		}
		names := make([]string, len(group))
		for j, f := range group {
			names[j] = f.name
		}
		steps = append(steps, FormStep{Title: titles[i], Fields: names, Surface: surface})
	}
	return steps, nil
}

func formFields(schema *jsonschema.Schema) ([]field, error) {
	if schema == nil || (schema.Type != "object" && schema.Type != "") || len(schema.Properties) == 0 {
		return nil, errors.New("a2ui: a form needs an object schema with properties")
	}
	if len(schema.Properties) > maxFormFields {
		return nil, errors.New("a2ui: schema has too many fields for a form")
	}
	// Required fields come first, in the order the schema lists them; the rest follow by name.
	var names []string
	for _, name := range schema.Required {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	var optional []string
	for name := range schema.Properties {
		if !slices.Contains(schema.Required, name) {
			optional = append(optional, name)
		}
	}
	sort.Strings(optional)
	names = append(names, optional...)
	fields := make([]field, 0, len(names))
	for _, name := range names {
		prop, ok := schema.Properties[name]
		if !ok || prop == nil || !fieldNamePattern.MatchString(name) {
			return nil, fmt.Errorf("a2ui: field %q cannot be shown in a form", name)
		}
		if err := checkFieldSchema(name, prop); err != nil {
			return nil, err
		}
		fields = append(fields, field{name: name, schema: prop, required: slices.Contains(schema.Required, name)})
	}
	return fields, nil
}

func checkFieldSchema(name string, prop *jsonschema.Schema) error {
	switch prop.Type {
	case "string", "integer":
	default:
		return fmt.Errorf("a2ui: field %q has type %q, which a form cannot render", name, prop.Type)
	}
	if prop.Type == "integer" && (len(prop.Enum) > 0 || prop.Pattern != "") {
		return fmt.Errorf("a2ui: integer field %q cannot carry enum or pattern", name)
	}
	if len(prop.Title) > 100 {
		return fmt.Errorf("a2ui: field %q has a title over 100 bytes", name)
	}
	if prop.Pattern != "" {
		// Go-only syntax such as (?i) would pass here and fail in the browser; the length cap leaves room for the optional-field wrapper.
		if _, err := regexp.Compile(prop.Pattern); err != nil || len(prop.Pattern) > 250 || flagGroup.MatchString(prop.Pattern) {
			return fmt.Errorf("a2ui: field %q has a pattern the renderer cannot check", name)
		}
	}
	if min, max := prop.MinLength, prop.MaxLength; (min != nil && (*min < 0 || *min > 1000)) || (max != nil && (*max < 1 || *max > 1000)) || (min != nil && max != nil && *min > *max) {
		return fmt.Errorf("a2ui: field %q has an unusable length limit", name)
	}
	if protection, present := prop.Extra[ProtectedKeyword]; present {
		if protection != "sensitive" && protection != "secret" {
			return fmt.Errorf("a2ui: field %q has an unknown %s value", name, ProtectedKeyword)
		}
		if prop.Type != "string" {
			return fmt.Errorf("a2ui: protected field %q must be text", name)
		}
	}
	if len(prop.Enum) > 50 {
		return fmt.Errorf("a2ui: field %q has too many enum values", name)
	}
	for _, option := range prop.Enum {
		if value, ok := option.(string); !ok || value == "" || len(value) > 200 {
			return fmt.Errorf("a2ui: field %q has an enum value that is not a short non-empty string", name)
		}
	}
	if _, protected := prop.Extra[ProtectedKeyword]; protected && len(prop.Enum) > 0 {
		return fmt.Errorf("a2ui: protected field %q cannot be a picker", name)
	}
	return nil
}

// stepGroups splits the fields by the steps extension, or keeps them in one step.
func stepGroups(schema *jsonschema.Schema, fields []field) ([][]field, []string, error) {
	raw, present := schema.Extra[StepsKeyword]
	if !present {
		return [][]field{fields}, []string{""}, nil
	}
	encoded, _ := json.Marshal(raw)
	var declared []struct {
		Title  string   `json:"title"`
		Fields []string `json:"fields"`
	}
	if err := json.Unmarshal(encoded, &declared); err != nil || len(declared) == 0 || len(declared) > 5 {
		return nil, nil, errors.New("a2ui: " + StepsKeyword + " is malformed")
	}
	byName := map[string]field{}
	for _, f := range fields {
		byName[f.name] = f
	}
	used := map[string]bool{}
	groups := make([][]field, len(declared))
	titles := make([]string, len(declared))
	for i, step := range declared {
		if len(step.Fields) == 0 || step.Title == "" || len(step.Title) > 100 {
			return nil, nil, errors.New("a2ui: " + StepsKeyword + " has an empty or untitled step")
		}
		titles[i] = step.Title
		for _, name := range step.Fields {
			f, ok := byName[name]
			if !ok || used[name] {
				return nil, nil, fmt.Errorf("a2ui: step field %q is unknown or repeated", name)
			}
			used[name] = true
			groups[i] = append(groups[i], f)
		}
	}
	if len(used) != len(fields) {
		return nil, nil, errors.New("a2ui: every field must belong to a step")
	}
	return groups, titles, nil
}

// FormSurfaceID is the stable id of a tool's form step, so a later change to
// the same form is an update of the open surface instead of a second form.
func FormSurfaceID(tool string, step int) string {
	sum := sha256.Sum256([]byte("form\x00" + tool + "\x00" + strconv.Itoa(step)))
	return "form_" + hex.EncodeToString(sum[:12])
}

// FormUpdate returns update messages that move the open form step to the state
// FormFromTool would build with prefill (for example after the agent learns a
// value). Orphaned components are left for the client to prune.
func FormUpdate(tool contract.Tool, step int, prefill map[string]any) ([]json.RawMessage, error) {
	if !toolNamePattern.MatchString(tool.Name) {
		return nil, errors.New("a2ui: tool name is not valid for a form")
	}
	fields, err := formFields(tool.InputSchema)
	if err != nil {
		return nil, err
	}
	groups, titles, err := stepGroups(tool.InputSchema, fields)
	if err != nil {
		return nil, err
	}
	if step < 0 || step >= len(groups) {
		return nil, errors.New("a2ui: no such form step")
	}
	s := &Surface{ID: FormSurfaceID(tool.Name, step), Model: map[string]any{}}
	buildStep(s, tool, groups[step], titles[step], step == len(groups)-1, prefill)
	components, err := UpdateComponents(s.ID, s.Components...)
	if err != nil {
		return nil, err
	}
	out := []json.RawMessage{components}
	for _, f := range groups[step] {
		if _, sensitive := f.schema.Extra[ProtectedKeyword]; sensitive {
			continue // the user's own typing is never overwritten by the server
		}
		message, err := UpdateDataModel(s.ID, "/"+f.name, s.Model[f.name])
		if err != nil {
			return nil, err
		}
		out = append(out, message)
	}
	return out, nil
}

func buildStep(s *Surface, tool contract.Tool, group []field, title string, last bool, prefill map[string]any) {
	if title == "" {
		title = humanize(tool.Name)
	}
	children := []string{"title"}
	s.Add(Heading("title", title))
	if tool.Description != "" && title == humanize(tool.Name) {
		children = append(children, "description")
		s.Add(Text("description", truncate(tool.Description, 400), "body"))
	}
	context := map[string]any{}
	for i, f := range group {
		id := "f" + strconv.Itoa(i+1)
		path := "/" + f.name
		label := f.schema.Title
		if label == "" {
			label = humanize(f.name)
		}
		var checks []Check
		if f.required {
			checks = append(checks, Required(path, label+" is required."))
		}
		if f.protection() != "" {
			if f.protection() == "sensitive" {
				id = SensitiveIDPrefix + strconv.Itoa(i+1)
			}
			// The binding holds a handle, so pattern and length checks would test the handle; the server checks the real value when it is posted.
			s.Add(ProtectedField(id, label, path, checks...))
			s.Model[f.name] = ""
			children = append(children, id)
			context[f.name] = Path(path)
			continue
		}
		if f.schema.Type == "integer" {
			checks = append(checks, optionalRegex(path, `^-?\d{1,15}$`, label+" must be a whole number.", f.required))
		}
		if f.schema.Pattern != "" {
			checks = append(checks, optionalRegex(path, f.schema.Pattern, "Enter a valid "+strings.ToLower(label)+".", f.required))
		}
		if length := lengthPattern(f.schema); length != "" {
			checks = append(checks, optionalRegex(path, length, label+" has the wrong length.", f.required))
		}
		if len(f.schema.Enum) > 0 {
			options := make([]Option, len(f.schema.Enum))
			for j, value := range f.schema.Enum {
				options[j] = Option{Label: value.(string), Value: value.(string)}
			}
			s.Add(ChoicePicker(id, label, path, options, checks...))
			s.Model[f.name] = prefilledChoice(prefill[f.name], options)
		} else {
			s.Add(TextField(id, label, path, checks...))
			s.Model[f.name] = prefilledText(f, prefill[f.name])
		}
		children = append(children, id)
		context[f.name] = Path(path)
	}
	event, label := "next:"+tool.Name, "Continue"
	if last {
		event, label = "submit:"+tool.Name, "Submit"
	}
	children = append(children, "submit")
	s.Add(Button("submit", "submit_label", event, context), Text("submit_label", label, "body"))
	s.Components = append([]Component{Column("root", children)}, s.Components...)
}

// optionalRegex applies pattern to required fields as given and to optional
// ones only when they are not empty.
func optionalRegex(path, pattern, message string, required bool) Check {
	if !required {
		pattern = "^(?:$|(?:" + pattern + "))$"
	}
	return Regex(path, pattern, message)
}

func lengthPattern(schema *jsonschema.Schema) string {
	if schema.MinLength == nil && schema.MaxLength == nil {
		return ""
	}
	min, max := 0, ""
	if schema.MinLength != nil {
		min = *schema.MinLength
	}
	if schema.MaxLength != nil {
		max = strconv.Itoa(*schema.MaxLength)
	}
	return fmt.Sprintf(`^[\s\S]{%d,%s}$`, min, max)
}

func prefilledChoice(value any, options []Option) []string {
	text, _ := value.(string)
	for _, option := range options {
		if option.Value == text {
			return []string{text}
		}
	}
	return []string{}
}

// prefilledText copies a masked string from the agent.
func prefilledText(f field, value any) string {
	text, _ := value.(string)
	if len(text) > 200 {
		return ""
	}
	return text
}

func humanize(name string) string {
	var out []rune
	for i, r := range name {
		switch {
		case r == '_':
			out = append(out, ' ')
		case i > 0 && r >= 'A' && r <= 'Z':
			out = append(out, ' ', r+('a'-'A'))
		default:
			out = append(out, r)
		}
	}
	text := string(out)
	return strings.ToUpper(text[:1]) + text[1:]
}

func truncate(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return strings.ToValidUTF8(text[:limit], "") + "…"
}
