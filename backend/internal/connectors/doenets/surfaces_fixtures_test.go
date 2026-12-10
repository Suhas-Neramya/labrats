package doenets

import (
	"testing"

	"gov-ai/backend/internal/a2ui/surfacefix"
)

// TestServiceBrowserFixture keeps the service browser surface for the frontend contract test.
func TestServiceBrowserFixture(t *testing.T) {
	surfacefix.Check(t, "chat_doenets_", map[string]any{"services": Form()})
}
