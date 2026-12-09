package connectors

import (
	"gov-ai/backend/internal/connectors/aswesuma"
	"gov-ai/backend/internal/connectors/contract"
	"gov-ai/backend/internal/connectors/dmc"
	"gov-ai/backend/internal/connectors/doenets"
	"gov-ai/backend/internal/connectors/drp"
	"gov-ai/backend/internal/connectors/govlk"
	"gov-ai/backend/internal/connectors/ird"
	"gov-ai/backend/internal/jobs"
	"gov-ai/backend/internal/lookups"
)

// Deps are the shared clients connectors are built from.
type Deps struct {
	Lookups *lookups.Client
	DoENETS *doenets.Client
	Jobs    *jobs.Manager
}

// All lists every connector, one line each. Add a connector here.
func All(d Deps) []contract.Connector {
	return []contract.Connector{
		doenets.NewConnector(d.Lookups, d.DoENETS, d.Jobs),
		govlk.NewConnector(nil),
		drp.NewConnector(nil),
		ird.NewConnector(nil),
		dmc.NewConnector(nil),
		aswesuma.New(nil),
	}
}

// Default builds the registry from every connector, with jobs for the core
// job-status tool.
func Default(d Deps) *Registry {
	r := MustNew(All(d)...)
	r.jobs = d.Jobs
	return r
}
