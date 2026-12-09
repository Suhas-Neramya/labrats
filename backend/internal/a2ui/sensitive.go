package a2ui

import (
	"encoding/json"
	"errors"
	"regexp"
)

var handlePattern = regexp.MustCompile(`^⟦pii:[a-z_]+:[0-9a-f]{32}⟧$`)

// SensitiveValue builds a surface that shows one masked value to its owner. The
// surface holds only the handle; the frontend fetches the value from the backend
// for the owner and binds it at /value, so the value never passes through the model.
func SensitiveValue(handle, label string) ([]json.RawMessage, error) {
	if !handlePattern.MatchString(handle) {
		return nil, errors.New("a2ui: not a placeholder handle")
	}
	s, err := NewSurface("sensitive_value")
	if err != nil {
		return nil, err
	}
	s.Model = map[string]any{"handle": handle, "value": ""}
	s.Add(
		Column("root", []string{"label", "value"}),
		Text("label", label, "caption"),
		Component{"id": "value", "component": "Text", "text": Path("/value"), "variant": "body"},
	)
	return s.Messages()
}
