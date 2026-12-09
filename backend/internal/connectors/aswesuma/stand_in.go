package aswesuma

// Local copy of the Contract 1 shapes (Result is a guess). Replaced by
// internal/connectors types when T02 lands.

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

type ownerCtxKey struct{}

// WithOwner tags ctx with the owner id used for rate limiting; the T02
// dispatcher supplies the owner in the real contract.
func WithOwner(ctx context.Context, ownerID string) context.Context {
	return context.WithValue(ctx, ownerCtxKey{}, ownerID)
}

func ownerFrom(ctx context.Context) string {
	owner, _ := ctx.Value(ownerCtxKey{}).(string)
	return owner
}
