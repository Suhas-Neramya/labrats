package a2ui

import (
	"context"
	"encoding/json"

	"github.com/google/jsonschema-go/jsonschema"
)

// Tool and Result are local stand-ins for ticket T02's connector types. They
// copy the frozen shapes of spec Contract 1 (Tool) and Contract 2 (Job.Summary
// and Job.Surface) and nothing more. When T02 lands, delete this file and point
// the forms code at connectors.Tool, connectors.Result and the registry; the
// field names are identical, so nothing else in the package changes.
type Tool struct {
	Name, Description string
	InputSchema       *jsonschema.Schema
	Handler           func(ctx context.Context, in map[string]any) (Result, error)
}

// Result is what a tool handler returns: Summary is safe for the agent, Surface
// is a private A2UI result for the UI only.
type Result struct {
	Summary string
	Surface []json.RawMessage
}

// ToolLookup is the only part of T02's registry that the form code needs.
type ToolLookup interface {
	Tool(name string) (Tool, bool)
}
