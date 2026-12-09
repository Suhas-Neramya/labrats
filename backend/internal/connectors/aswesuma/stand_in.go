package aswesuma

// Stand-in for the Contract 1 shapes (spec.md) until T02 lands
// internal/connectors. Delete this file at rebase and import the real types;
// the field names below copy the frozen contract, Result is the only guess.

import (
	"context"
	"encoding/json"

	"github.com/google/jsonschema-go/jsonschema"
)

type I18n map[string]string // en, si, ta

type ServiceKind string

const (
	InfoKind        ServiceKind = "info"
	LookupKind      ServiceKind = "lookup"
	ApplicationKind ServiceKind = "application"
	BookingKind     ServiceKind = "booking"
	StatusKind      ServiceKind = "status"
)

type HumanStepKind string

type Agency struct {
	ID    string
	Name  I18n
	Home  string
	Notes I18n
}

type InputSpec struct {
	Name      string
	Label     I18n
	Required  bool
	Protected string // "", "sensitive" or "secret"
}

type Service struct {
	ID, AgencyID string
	Title        I18n
	Kind         ServiceKind
	Connected    bool
	Inputs       []InputSpec
	HumanSteps   []HumanStepKind
	Steps        []I18n
	OfficialURL  string
}

// Result: Summary is safe for the agent; Surface goes only to the UI.
type Result struct {
	Summary string
	Surface []json.RawMessage
}

type Tool struct {
	Name, Description string
	InputSchema       *jsonschema.Schema
	Handler           func(ctx context.Context, in map[string]any) (Result, error)
}

type Connector interface {
	Agency() Agency
	Services() []Service
	Tools() []Tool
}
