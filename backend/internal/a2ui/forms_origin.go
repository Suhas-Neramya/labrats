package a2ui

import "context"

type formOriginKey struct{}

func fromForm(ctx context.Context) context.Context {
	return context.WithValue(ctx, formOriginKey{}, true)
}

// FromForm reports whether a person started this tool call by submitting a form, not the agent or an /mcp client.
func FromForm(ctx context.Context) bool {
	started, _ := ctx.Value(formOriginKey{}).(bool)
	return started
}
