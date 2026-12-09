// Package contract defines Contract 1 of the GOVAI PoC: how an agency becomes a
// GOVAIMCP connector. Connectors import this package; the registry in the parent
// connectors package reads it.
package contract

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"
)

// I18n is user-visible text in English, Sinhala and Tamil. English is required;
// the others fall back to English when empty.
type I18n struct {
	En string `json:"en"`
	Si string `json:"si,omitempty"`
	Ta string `json:"ta,omitempty"`
}

// In returns the text for a language code (en, si or ta), falling back to English.
func (t I18n) In(language string) string {
	switch language {
	case "si":
		if t.Si != "" {
			return t.Si
		}
	case "ta":
		if t.Ta != "" {
			return t.Ta
		}
	}
	return t.En
}

// Agency is the government body a connector serves.
type Agency struct {
	ID          string `json:"id"`
	Name        I18n   `json:"name"`
	HomeURL     string `json:"homeUrl"`
	AccessNotes string `json:"accessNotes,omitempty"`
}

type ServiceKind string

const (
	KindInfo        ServiceKind = "info"
	KindLookup      ServiceKind = "lookup"
	KindApplication ServiceKind = "application"
	KindBooking     ServiceKind = "booking"
	KindStatus      ServiceKind = "status"
)

type HumanStepKind string

const (
	StepCaptchaImage   HumanStepKind = "captcha_image"
	StepCaptchaClick   HumanStepKind = "captcha_click"
	StepOTP            HumanStepKind = "otp"
	StepConfirm        HumanStepKind = "confirm"
	StepPaymentHandoff HumanStepKind = "payment_handoff"
	StepUpload         HumanStepKind = "upload"
)

// InputSpec is one thing the user must provide. Sensitive inputs are collected
// only in protected UI and never pass through the model.
type InputSpec struct {
	Name      string `json:"name"`
	Label     I18n   `json:"label"`
	Sensitive bool   `json:"sensitive,omitempty"`
}

// Service is one catalog entry. Connected services have working, tested tools;
// the rest are guidance plus an official link.
type Service struct {
	ID          string          `json:"id"`
	AgencyID    string          `json:"agencyId"`
	Title       I18n            `json:"title"`
	Summary     I18n            `json:"summary"`
	Category    string          `json:"category"`
	Kind        ServiceKind     `json:"kind"`
	Connected   bool            `json:"connected"`
	Inputs      []InputSpec     `json:"inputs,omitempty"`
	HumanSteps  []HumanStepKind `json:"humanSteps,omitempty"`
	Steps       []I18n          `json:"steps,omitempty"`
	OfficialURL string          `json:"officialUrl"`
	// Keywords are extra words people use for this service; discovery matches them.
	Keywords []string `json:"-"`
}

// Result is what a tool returns. Data is the structured content the agent sees,
// so it must never hold private results; those go to the UI only.
type Result struct {
	Data any
}

// Tool is one GOVAIMCP tool. Connector tool names are "<agency>_<action>".
// The handler receives arguments already validated against InputSchema.
type Tool struct {
	Name        string
	Description string
	InputSchema *jsonschema.Schema
	Handler     func(ctx context.Context, in map[string]any) (Result, error)
}

// Connector exposes one agency's services as tools.
type Connector interface {
	Agency() Agency
	Services() []Service
	Tools() []Tool
}

// FormProvider is implemented by connectors whose services have a trusted A2UI
// form. get_service_form calls it for the connector that owns the service.
type FormProvider interface {
	ServiceForm(ctx context.Context, serviceID string, in map[string]any) (Result, error)
}

// NewTool builds a Tool whose input schema is inferred from In, the same way the
// MCP SDK infers it, and whose handler receives the arguments decoded into In.
func NewTool[In any](name, description string, handle func(context.Context, In) (any, error)) Tool {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic(fmt.Sprintf("tool %s: input schema: %v", name, err))
	}
	return Tool{Name: name, Description: description, InputSchema: schema, Handler: func(ctx context.Context, args map[string]any) (Result, error) {
		var in In
		if err := Decode(args, &in); err != nil {
			return Result{}, err
		}
		data, err := handle(ctx, in)
		return Result{Data: data}, err
	}}
}

// Decode copies validated tool arguments into a typed value.
func Decode(args map[string]any, out any) error {
	if args == nil {
		args = map[string]any{}
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	return nil
}
