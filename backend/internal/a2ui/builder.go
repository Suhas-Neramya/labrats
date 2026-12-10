package a2ui

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
)

// Version is the A2UI protocol version every surface in this package speaks.
const Version = "1.0"

// CatalogID is the Basic catalog v1 id. It is the only catalog GOVAI renders.
const CatalogID = "https://a2ui.org/specification/v1_0/catalogs/basic/catalog.json"

// Component is one entry of a surface's flat component list.
type Component map[string]any

// Option is one choice of a ChoicePicker. Label and value are copied exactly,
// for example the year label "2025(2026)".
type Option struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Surface collects the components and data model of one v1.0 surface. The
// whole surface is sent as a single createSurface message.
type Surface struct {
	ID         string
	Components []Component
	Model      map[string]any
}

// NewSurface starts a surface with a random id of the form prefix_<24 hex>.
func NewSurface(prefix string) (*Surface, error) {
	var idBytes [12]byte
	if _, err := rand.Read(idBytes[:]); err != nil {
		return nil, errors.New("a2ui: secure surface id generation failed")
	}
	return &Surface{ID: prefix + "_" + hex.EncodeToString(idBytes[:]), Model: map[string]any{}}, nil
}

// Add appends components to the surface.
func (s *Surface) Add(components ...Component) { s.Components = append(s.Components, components...) }

// Messages validates the surface and returns it as one createSurface message.
// A surface that fails validation is never returned.
func (s *Surface) Messages() ([]json.RawMessage, error) {
	message := map[string]any{"version": Version, "createSurface": map[string]any{
		"surfaceId":  s.ID,
		"catalogId":  CatalogID,
		"dataModel":  s.Model,
		"components": s.Components,
	}}
	encoded, err := json.Marshal(message)
	if err != nil {
		return nil, err
	}
	out := []json.RawMessage{encoded}
	if err := Validate(out); err != nil {
		return nil, err
	}
	return out, nil
}

// Path is a v1.0 data binding.
func Path(path string) map[string]string { return map[string]string{"@path": path} }

// Check is one @checks entry: a validation function call and its message.
type Check map[string]any

// Required fails while the bound value is empty.
func Required(path, message string) Check {
	return Check{"condition": map[string]any{"@call": "required", "args": map[string]any{"value": Path(path)}}, "message": message}
}

// Regex fails while the bound value does not match pattern.
func Regex(path, pattern, message string) Check {
	return Check{"condition": map[string]any{"@call": "regex", "args": map[string]any{"value": Path(path), "pattern": pattern}}, "message": message}
}

func withChecks(c Component, checks []Check) Component {
	if len(checks) > 0 {
		c["@checks"] = checks
	}
	return c
}

// Text is body or caption text.
func Text(id, text, variant string) Component {
	return Component{"id": id, "component": "Text", "text": text, "variant": variant}
}

// Heading is a Text whose Markdown marker makes it a heading; v1.0 has no h3 variant.
func Heading(id, text string) Component {
	return Component{"id": id, "component": "Text", "text": "### " + text, "variant": "body"}
}

// Column stacks children vertically.
func Column(id string, children []string) Component {
	return Component{"id": id, "component": "Column", "children": children}
}

// Row lays children out horizontally.
func Row(id string, children []string) Component {
	return Component{"id": id, "component": "Row", "children": children}
}

// ChoicePicker is a single-choice picker bound to a string list at path.
func ChoicePicker(id, label, path string, options []Option, checks ...Check) Component {
	return withChecks(Component{"id": id, "component": "ChoicePicker", "label": label, "variant": "mutuallyExclusive", "options": options, "value": Path(path)}, checks)
}

// TextField is a short text input bound to a string at path.
func TextField(id, label, path string, checks ...Check) Component {
	return withChecks(Component{"id": id, "component": "TextField", "label": label, "variant": "shortText", "value": Path(path)}, checks)
}

// Button is a primary button whose label is the Text component labelID. The
// event context holds bindings only; the renderer resolves them at click time.
func Button(id, labelID, event string, context map[string]any) Component {
	return Component{"id": id, "component": "Button", "child": labelID, "variant": "primary", "action": map[string]any{"event": map[string]any{"name": event, "context": context}}}
}

func updateMessage(kind string, body map[string]any) (json.RawMessage, error) {
	encoded, err := json.Marshal(map[string]any{"version": Version, kind: body})
	if err != nil {
		return nil, err
	}
	if err := Validate([]json.RawMessage{encoded}); err != nil {
		return nil, err
	}
	return encoded, nil
}

// UpdateComponents replaces or adds components of an existing surface.
func UpdateComponents(surfaceID string, comps ...Component) (json.RawMessage, error) {
	return updateMessage("updateComponents", map[string]any{"surfaceId": surfaceID, "components": comps})
}

// UpdateDataModel writes value at path of an existing surface; an empty path
// replaces the whole model, which must then be an object.
func UpdateDataModel(surfaceID, path string, value any) (json.RawMessage, error) {
	body := map[string]any{"surfaceId": surfaceID, "value": value}
	if path != "" {
		body["path"] = path
	}
	return updateMessage("updateDataModel", body)
}

// DeleteSurface removes an existing surface.
func DeleteSurface(surfaceID string) (json.RawMessage, error) {
	return updateMessage("deleteSurface", map[string]any{"surfaceId": surfaceID})
}
