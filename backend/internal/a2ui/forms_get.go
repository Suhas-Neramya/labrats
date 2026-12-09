package a2ui

import (
	"context"
	"encoding/json"
	"errors"
)

// GetServiceForm is the handler of the core get_service_form tool: given a tool
// name and the masked values the agent already has, it returns the form as
// A2UI surfaces, one createSurface message per step, in Result.Surface for the
// UI only. The agent gets a status line in Summary. T02 registers it as a core
// tool; it lives here until the connectors package exists.
func GetServiceForm(tools ToolLookup) func(ctx context.Context, in map[string]any) (Result, error) {
	return func(_ context.Context, in map[string]any) (Result, error) {
		name, _ := in["tool"].(string)
		tool, ok := tools.Tool(name)
		if !ok {
			return Result{}, errors.New("unknown service tool")
		}
		prefill, _ := in["prefill"].(map[string]any)
		lang, _ := in["language"].(string)
		steps, err := FormFromTool(tool, prefill, lang)
		if err != nil {
			return Result{}, err
		}
		var surface []json.RawMessage
		for _, step := range steps {
			surface = append(surface, step.Surface...)
		}
		return Result{Summary: "Form shown to the user for " + tool.Name + ".", Surface: surface}, nil
	}
}
