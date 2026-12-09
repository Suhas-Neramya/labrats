package a2ui

import (
	"encoding/json"
	"errors"

	"gov-ai/backend/internal/connectors/contract"
)

// GetServiceForm builds the form of one tool from its input schema: given a tool
// name and the masked values the agent already has, it returns every step as an
// A2UI surface for the UI only. The agent gets a status line, never the
// surfaces' values. The core get_service_form tool calls it when asked for a
// tool.
func GetServiceForm(tools ToolLookup, name string, prefill map[string]any, lang string) (contract.Result, error) {
	tool, ok := tools.Tool(name)
	if !ok {
		return contract.Result{}, errors.New("unknown service tool")
	}
	steps, err := FormFromTool(tool, prefill, lang)
	if err != nil {
		return contract.Result{}, err
	}
	var surface []json.RawMessage
	for _, step := range steps {
		surface = append(surface, step.Surface...)
	}
	return contract.Result{Data: Outcome{Summary: "Form shown to the user for " + tool.Name + ".", A2UI: surface}}, nil
}
