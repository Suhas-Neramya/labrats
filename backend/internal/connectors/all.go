package connectors

import (
	"gov-ai/backend/internal/connectors/contract"
	"gov-ai/backend/internal/connectors/doenets"
	"gov-ai/backend/internal/connectors/govlk"
	"gov-ai/backend/internal/lookups"
)

// Deps are the shared clients connectors are built from.
type Deps struct {
	Lookups *lookups.Client
	DoENETS *doenets.Client
}

// All lists every connector, one line each. Add a connector here.
func All(d Deps) []contract.Connector {
	return []contract.Connector{
		doenets.NewConnector(d.Lookups, d.DoENETS),
		govlk.NewConnector(nil),
	}
}
