package a2ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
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
	"Column":       {"id", "component", "children"},
	"Row":          {"id", "component", "children"},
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
	if len(messages) != 1 {
		return errors.New("a2ui: a surface is exactly one createSurface message")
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
	}
	return validateTree(byID)
}

func validateComponent(id, kind string, c map[string]any) error {
	switch kind {
	case "Text":
		text, ok := c["text"].(string)
		variant, _ := c["variant"].(string)
		if !ok || len(text) > maxTextBytes || (variant != "" && variant != "body" && variant != "caption") {
			return fmt.Errorf("a2ui: text %q must be body or caption text of at most %d bytes", id, maxTextBytes)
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
		if (c["variant"] != nil && c["variant"] != "shortText") || !isBinding(c["value"]) || !nonEmptyString(c["label"]) {
			return fmt.Errorf("a2ui: text field %q is malformed", id)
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
		case "Column", "Row":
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

func nonEmptyString(value any) bool { s, ok := value.(string); return ok && s != "" }

func contains(list []string, item string) bool {
	for _, entry := range list {
		if entry == item {
			return true
		}
	}
	return false
}
