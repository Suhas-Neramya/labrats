package a2ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const (
	maxSurfaceBytes = 128 << 10
	maxComponents   = 200
	maxTextBytes    = 4000
)

var (
	idPattern        = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}$`)
	surfaceIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}_[0-9a-f]{24}$`)
)

// componentKeys lists the keys each allowed component may carry. Anything not
// listed is rejected, so a new component or property needs a deliberate change.
var componentKeys = map[string][]string{
	"Column":       {"id", "component", "children", "align"},
	"Row":          {"id", "component", "children", "justify"},
	"Card":         {"id", "component", "child"},
	"List":         {"id", "component", "children", "direction"},
	"Divider":      {"id", "component", "axis"},
	"Text":         {"id", "component", "text", "variant"},
	"ChoicePicker": {"id", "component", "label", "variant", "options", "value", "@checks"},
	"TextField":    {"id", "component", "label", "variant", "value", "@checks"},
	"Button":       {"id", "component", "child", "variant", "action"},
}

var checkFunctions = map[string]bool{"required": true, "regex": true, "length": true}

// Validate checks that messages are a well-formed A2UI v1.0 surface drawn
// from the components this package builds. It is the gate for everything the
// server emits. It rejects v0.9 shapes (bare "path" bindings, bare "checks",
// the h3 variant, theme) and unknown components or keys.
func Validate(messages []json.RawMessage) error {
	if len(messages) == 0 {
		return errors.New("a2ui: no messages")
	}
	if len(messages) > 1 || !createsSurface(messages[0]) {
		return validateUpdates(messages)
	}
	if len(messages[0]) > maxSurfaceBytes {
		return errors.New("a2ui: surface exceeds the size limit")
	}
	var message map[string]json.RawMessage
	if err := json.Unmarshal(messages[0], &message); err != nil {
		return fmt.Errorf("a2ui: message is not an object: %w", err)
	}
	var version string
	if json.Unmarshal(message["version"], &version) != nil || version != Version || len(message) != 2 {
		return errors.New("a2ui: message must be {version: \"1.0\", createSurface}")
	}
	var create struct {
		SurfaceID  string                     `json:"surfaceId"`
		CatalogID  string                     `json:"catalogId"`
		DataModel  map[string]json.RawMessage `json:"dataModel"`
		Components []map[string]any           `json:"components"`
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(message["createSurface"], &raw) != nil || json.Unmarshal(message["createSurface"], &create) != nil {
		return errors.New("a2ui: createSurface is malformed")
	}
	for key := range raw {
		switch key {
		case "surfaceId", "catalogId", "dataModel", "components":
		default:
			return fmt.Errorf("a2ui: createSurface has unsupported key %q", key)
		}
	}
	if !surfaceIDPattern.MatchString(create.SurfaceID) {
		return errors.New("a2ui: invalid surface id")
	}
	if create.CatalogID != CatalogID {
		return errors.New("a2ui: unsupported catalog")
	}
	if create.DataModel == nil || len(create.Components) == 0 || len(create.Components) > maxComponents {
		return errors.New("a2ui: surface needs a data model and between 1 and 200 components")
	}
	byID := map[string]map[string]any{}
	for _, component := range create.Components {
		if err := checkComponent(component, byID); err != nil {
			return err
		}
	}
	return validateTree(byID)
}

// checkComponent applies the per-component rules shared by createSurface and
// updateComponents, and records the component in byID.
func checkComponent(component map[string]any, byID map[string]map[string]any) error {
	id, _ := component["id"].(string)
	kind, _ := component["component"].(string)
	allowed, ok := componentKeys[kind]
	if !idPattern.MatchString(id) || !ok || byID[id] != nil {
		return fmt.Errorf("a2ui: invalid or duplicate component %q (%s)", id, kind)
	}
	for key := range component {
		if !contains(allowed, key) {
			return fmt.Errorf("a2ui: component %q has unsupported key %q", id, key)
		}
	}
	if err := validateComponent(id, kind, component); err != nil {
		return err
	}
	byID[id] = component
	return nil
}

func validateComponent(id, kind string, c map[string]any) error {
	switch kind {
	case "Text":
		if m, _ := c["text"].(map[string]any); isBinding(m) && m["@path"] == "/value" {
			if c["variant"] != "body" {
				return fmt.Errorf("a2ui: bound text %q must be body text", id)
			}
			break
		}
		text, ok := c["text"].(string)
		variant, _ := c["variant"].(string)
		if !ok && isTextBinding(c["text"]) {
			ok = true
		}
		if !ok || len(text) > maxTextBytes || (variant != "" && variant != "body" && variant != "caption") {
			return fmt.Errorf("a2ui: text %q must be body or caption text of at most %d bytes", id, maxTextBytes)
		}
	case "Column", "Row", "List":
		for _, key := range []string{"align", "justify", "direction"} {
			if value, present := c[key]; present {
				if s, _ := value.(string); !contains(layoutEnums[key], s) {
					return fmt.Errorf("a2ui: component %q has an invalid %s", id, key)
				}
			}
		}
	case "Divider":
		if axis, present := c["axis"]; present && !contains(layoutEnums["axis"], fmt.Sprint(axis)) {
			return fmt.Errorf("a2ui: divider %q has an invalid axis", id)
		}
	case "ChoicePicker":
		options, ok := c["options"].([]any)
		if (c["variant"] != nil && c["variant"] != "mutuallyExclusive") || !ok || len(options) == 0 || len(options) > 50 || !isBinding(c["value"]) || !nonEmptyString(c["label"]) {
			return fmt.Errorf("a2ui: picker %q is malformed", id)
		}
		for _, option := range options {
			item, ok := option.(map[string]any)
			if !ok || len(item) != 2 || !nonEmptyString(item["label"]) || !nonEmptyString(item["value"]) {
				return fmt.Errorf("a2ui: picker %q has a malformed option", id)
			}
		}
	case "TextField":
		if (c["variant"] != nil && c["variant"] != "shortText" && c["variant"] != TextFieldProtected) || !isBinding(c["value"]) || !nonEmptyString(c["label"]) {
			return fmt.Errorf("a2ui: text field %q is malformed", id)
		}
		if c["variant"] == TextFieldProtected {
			// A protected field's binding holds a handle, so only the required check makes sense on it.
			checks, _ := c["@checks"].([]any)
			for _, entry := range checks {
				check, _ := entry.(map[string]any)
				condition, _ := check["condition"].(map[string]any)
				if condition["@call"] != "required" {
					return fmt.Errorf("a2ui: protected field %q may only carry the required check", id)
				}
			}
		}
	case "Button":
		action, _ := c["action"].(map[string]any)
		event, _ := action["event"].(map[string]any)
		context, _ := event["context"].(map[string]any)
		if (c["variant"] != nil && c["variant"] != "primary") || !nonEmptyString(c["child"]) || len(action) != 1 || len(event) != 2 || !nonEmptyString(event["name"]) || context == nil {
			return fmt.Errorf("a2ui: button %q is malformed", id)
		}
		for _, value := range context {
			if !isBinding(value) {
				return fmt.Errorf("a2ui: button %q context must hold bindings only", id)
			}
		}
	}
	if checks, present := c["@checks"]; present {
		list, ok := checks.([]any)
		if !ok || len(list) == 0 || len(list) > 5 {
			return fmt.Errorf("a2ui: component %q has malformed @checks", id)
		}
		for _, entry := range list {
			check, _ := entry.(map[string]any)
			condition, _ := check["condition"].(map[string]any)
			call, _ := condition["@call"].(string)
			if len(check) != 2 || !nonEmptyString(check["message"]) || !checkFunctions[call] {
				return fmt.Errorf("a2ui: component %q has a check that is not allowed", id)
			}
		}
	}
	return nil
}

// validateTree checks that every child reference resolves, the tree has a
// Column root, has no cycles or sharing, and leaves no component orphaned.
func validateTree(byID map[string]map[string]any) error {
	root := byID["root"]
	if root == nil || root["component"] != "Column" {
		return errors.New("a2ui: surface needs a Column with id root")
	}
	visited := map[string]bool{}
	var visit func(id string, trail map[string]bool) error
	visit = func(id string, trail map[string]bool) error {
		component := byID[id]
		if component == nil || trail[id] || visited[id] {
			return fmt.Errorf("a2ui: component %q is missing, shared or part of a cycle", id)
		}
		trail[id], visited[id] = true, true
		var refs []string
		switch component["component"] {
		case "Column", "Row", "List":
			if template, ok := component["children"].(map[string]any); ok && component["component"] == "List" {
				itemID, _ := template["componentId"].(string)
				path, _ := template["path"].(string)
				if len(template) != 2 || path != listPath || itemID == "" {
					return fmt.Errorf("a2ui: %q has a malformed list template", id)
				}
				refs = append(refs, itemID)
				break
			}
			list, ok := component["children"].([]any)
			if !ok || len(list) > maxComponents {
				return fmt.Errorf("a2ui: %q needs a children list", id)
			}
			for _, child := range list {
				name, ok := child.(string)
				if !ok {
					return fmt.Errorf("a2ui: %q has a non-id child", id)
				}
				refs = append(refs, name)
			}
		case "Card":
			child, _ := component["child"].(string)
			refs = append(refs, child)
		case "Button":
			label, _ := component["child"].(string)
			refs = append(refs, label)
		}
		for _, ref := range refs {
			if err := visit(ref, trail); err != nil {
				return err
			}
		}
		delete(trail, id)
		return nil
	}
	if err := visit("root", map[string]bool{}); err != nil {
		return err
	}
	if len(visited) != len(byID) {
		return errors.New("a2ui: surface has components unreachable from root")
	}
	return nil
}

func isBinding(value any) bool {
	m, ok := value.(map[string]any)
	path, _ := m["@path"].(string)
	return ok && len(m) == 1 && len(path) > 1 && path[0] == '/'
}

// isTextBinding accepts a Text binding to a result path (absolute) or a list item field (relative).
func isTextBinding(value any) bool {
	m, ok := value.(map[string]any)
	path, _ := m["@path"].(string)
	return ok && len(m) == 1 && (resultPaths[path] || itemPaths[path])
}

func nonEmptyString(value any) bool { s, ok := value.(string); return ok && s != "" }

func contains(list []string, item string) bool {
	for _, entry := range list {
		if entry == item {
			return true
		}
	}
	return false
}

// createsSurface routes by the message's top-level keys, never by its text:
// a notice that echoes user input must not turn an update into a createSurface.
func createsSurface(raw json.RawMessage) bool {
	var message map[string]json.RawMessage
	if json.Unmarshal(raw, &message) != nil {
		return false
	}
	_, ok := message["createSurface"]
	return ok
}

// updatablePaths are the only data model paths the server may write. The
// index number is the user's own and is never written by the server.
var updatablePaths = map[string]bool{"/exam": true, "/year": true}

// formFieldPath is a flat field of a generated form (see forms.go).
var formFieldPath = regexp.MustCompile(`^/[A-Za-z][A-Za-z0-9_]{0,40}$`)

// validateUpdates checks a batch of update messages for one existing surface.
func validateUpdates(messages []json.RawMessage) error {
	if len(messages) > 20 {
		return errors.New("a2ui: too many update messages")
	}
	total, surfaceID := 0, ""
	for _, raw := range messages {
		total += len(raw)
		if total > maxSurfaceBytes {
			return errors.New("a2ui: updates exceed the size limit")
		}
		var message map[string]json.RawMessage
		if err := json.Unmarshal(raw, &message); err != nil {
			return fmt.Errorf("a2ui: message is not an object: %w", err)
		}
		var version string
		if json.Unmarshal(message["version"], &version) != nil || version != Version || len(message) != 2 {
			return errors.New("a2ui: update must be {version: \"1.0\", <type>}")
		}
		var kind string
		var body json.RawMessage
		for key, value := range message {
			if key != "version" {
				kind, body = key, value
			}
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(body, &fields) != nil {
			return fmt.Errorf("a2ui: %s is malformed", kind)
		}
		var id string
		if json.Unmarshal(fields["surfaceId"], &id) != nil || !surfaceIDPattern.MatchString(id) || (surfaceID != "" && id != surfaceID) {
			return errors.New("a2ui: updates need one valid surface id")
		}
		surfaceID = id
		var err error
		switch kind {
		case "updateComponents":
			err = checkKeys(kind, fields, "surfaceId", "components")
			if err == nil {
				err = validateUpdateComponents(fields["components"])
			}
		case "updateDataModel":
			err = checkKeys(kind, fields, "surfaceId", "path", "value")
			if err == nil {
				err = validateUpdateDataModel(id, fields)
			}
		case "deleteSurface":
			err = checkKeys(kind, fields, "surfaceId")
		default:
			err = fmt.Errorf("a2ui: unsupported message %q", kind)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func checkKeys(kind string, fields map[string]json.RawMessage, allowed ...string) error {
	for key := range fields {
		if !contains(allowed, key) {
			return fmt.Errorf("a2ui: %s has unsupported key %q", kind, key)
		}
	}
	for _, key := range allowed {
		if _, ok := fields[key]; !ok && key != "path" {
			return fmt.Errorf("a2ui: %s needs %q", kind, key)
		}
	}
	return nil
}

func validateUpdateComponents(raw json.RawMessage) error {
	var components []map[string]any
	if json.Unmarshal(raw, &components) != nil || len(components) == 0 || len(components) > maxComponents {
		return errors.New("a2ui: updateComponents needs between 1 and 200 components")
	}
	byID := map[string]map[string]any{}
	for _, component := range components {
		if err := checkComponent(component, byID); err != nil {
			return err
		}
	}
	if root := byID["root"]; root != nil && root["component"] != "Column" {
		return errors.New("a2ui: root must be a Column")
	}
	return nil
}

func validateUpdateDataModel(surfaceID string, fields map[string]json.RawMessage) error {
	var path string
	if raw, ok := fields["path"]; ok && json.Unmarshal(raw, &path) != nil {
		return errors.New("a2ui: updateDataModel path must be a string")
	}
	var value any
	if json.Unmarshal(fields["value"], &value) != nil {
		return errors.New("a2ui: updateDataModel value is malformed")
	}
	generated := strings.HasPrefix(surfaceID, "form_")
	if path == "" && generated {
		return errors.New("a2ui: a generated form is updated one field at a time")
	}
	if path == "" {
		model, ok := value.(map[string]any)
		if !ok || len(model) != 3 || model["index"] != "" || model["exam"] == nil || model["year"] == nil {
			return errors.New("a2ui: a whole-model update needs exam, year and an empty index")
		}
		return nil
	}
	if !updatablePaths[path] && !(generated && formFieldPath.MatchString(path)) {
		return errors.New("a2ui: updateDataModel path is not allowed")
	}
	short := func(v any) bool { s, ok := v.(string); return ok && len(s) <= 500 }
	if list, ok := value.([]any); ok {
		if len(list) > 20 {
			return errors.New("a2ui: updateDataModel list is too long")
		}
		for _, item := range list {
			if !short(item) {
				return errors.New("a2ui: updateDataModel list items must be short strings")
			}
		}
		return nil
	}
	if !short(value) {
		return errors.New("a2ui: updateDataModel value must be a short string or list of strings")
	}
	return nil
}
