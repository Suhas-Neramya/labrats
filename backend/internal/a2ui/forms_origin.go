package a2ui

import "context"

type formOriginKey struct{}

// fromForm marks a context as one a person started by submitting a form.
func fromForm(ctx context.Context) context.Context {
	return context.WithValue(ctx, formOriginKey{}, true)
}

// FromForm reports whether the tool call comes from a submitted form, which a
// person started, and not from the agent or an outside MCP client. A tool that
// sends something to a portal on the person's behalf, such as a PIN by SMS,
// checks it so the model cannot start that action on its own.
func FromForm(ctx context.Context) bool {
	started, _ := ctx.Value(formOriginKey{}).(bool)
	return started
}
