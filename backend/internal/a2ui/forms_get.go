package a2ui

import (
	"errors"

	"gov-ai/backend/internal/connectors/contract"
)

// GetServiceForm builds the form of one tool from its input schema: given a tool
// name and the masked values the agent already has, it returns the first step as
// an A2UI surface for the UI only; FormStepAction serves the later steps, and the
// UI parser takes one createSurface per reply. The agent gets a status line,
// never the surface's values. The core get_service_form tool calls it when asked
// for a tool.
func GetServiceForm(tools ToolLookup, name string, prefill map[string]any, lang string) (contract.Result, error) {
	tool, ok := tools.Tool(name)
	if !ok {
		return contract.Result{}, errors.New("unknown service tool")
	}
	steps, err := FormFromTool(tool, prefill, lang)
	if err != nil {
		return contract.Result{}, err
	}
	if len(steps) == 0 {
		return contract.Result{}, errors.New("a2ui: the tool has no form steps")
	}
	return contract.Result{Data: Outcome{Summary: "Form shown to the user for " + tool.Name + ".", A2UI: steps[0].Surface}}, nil
}
