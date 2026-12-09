// Package connectors is the GOVAIMCP registry: it holds every connector, the
// guidance-only service inventory and the core tools that read them.
package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"gov-ai/backend/internal/connectors/contract"
	"gov-ai/backend/internal/jobs"
	"gov-ai/backend/internal/masking"
)

// Registry holds the registered connectors. It is read-only after New.
type Registry struct {
	connectors []contract.Connector
	agencies   map[string]contract.Agency
	services   []contract.Service
	owner      map[string]contract.Connector // service ID -> connector, connected services only
	tools      []contract.Tool
	byName     map[string]contract.Tool
	masker     masking.Masker
	jobs       *jobs.Manager
}

// New checks and registers connectors. Tool names must be "<agency>_<action>"
// and unique; service IDs must be unique across connectors. A connector service
// replaces the inventory entry with the same ID.
func New(connectors ...contract.Connector) (*Registry, error) {
	r := &Registry{agencies: map[string]contract.Agency{}, owner: map[string]contract.Connector{}, byName: map[string]contract.Tool{}}
	for _, a := range inventoryAgencies {
		r.agencies[a.ID] = a
	}
	for _, name := range coreToolNames {
		r.byName[name] = contract.Tool{}
	}
	for _, c := range connectors {
		agency := c.Agency()
		if agency.ID == "" || agency.Name.En == "" || strings.Contains(agency.ID, "_") {
			return nil, fmt.Errorf("connector agency %q needs an id without underscores and an English name", agency.ID)
		}
		if slices.ContainsFunc(r.connectors, func(other contract.Connector) bool { return other.Agency().ID == agency.ID }) {
			return nil, fmt.Errorf("agency %q is registered twice", agency.ID)
		}
		r.connectors = append(r.connectors, c)
		r.agencies[agency.ID] = agency
		for _, s := range c.Services() {
			if s.ID == "" || s.AgencyID != agency.ID || s.Title.En == "" || s.OfficialURL == "" {
				return nil, fmt.Errorf("service %q of %q needs an id, its agency id, an English title and an official URL", s.ID, agency.ID)
			}
			if _, taken := r.owner[s.ID]; taken {
				return nil, fmt.Errorf("service %q is registered twice", s.ID)
			}
			if s.Connected {
				r.owner[s.ID] = c
			}
			r.services = append(r.services, s)
		}
		for _, t := range c.Tools() {
			if !strings.HasPrefix(t.Name, agency.ID+"_") || len(t.Name) == len(agency.ID)+1 {
				return nil, fmt.Errorf("tool %q must be named %s_<action>", t.Name, agency.ID)
			}
			if _, taken := r.byName[t.Name]; taken {
				return nil, fmt.Errorf("tool %q is registered twice", t.Name)
			}
			if t.Handler == nil || t.InputSchema == nil || t.Description == "" {
				return nil, fmt.Errorf("tool %q needs a description, an input schema and a handler", t.Name)
			}
			r.tools = append(r.tools, t)
			r.byName[t.Name] = t
		}
	}
	registered := map[string]bool{}
	for _, s := range r.services {
		registered[s.ID] = true
	}
	for _, s := range inventory {
		if !registered[s.ID] {
			r.services = append(r.services, s)
		}
	}
	return r, nil
}

// MustNew is New for the fixed production list; a bad connector stops startup.
func MustNew(connectors ...contract.Connector) *Registry {
	r, err := New(connectors...)
	if err != nil {
		panic(err)
	}
	return r
}

// Tools returns every connector tool, in registration order.
func (r *Registry) Tools() []contract.Tool { return slices.Clone(r.tools) }

// SetMasker turns on unmasking; call it once before serving.
func (r *Registry) SetMasker(m masking.Masker) { r.masker = m }

var handleRE = regexp.MustCompile(`⟦pii:[a-z_]+:[0-9a-f]{32}⟧`)

// Call runs a connector tool. Placeholders in args are unmasked before the handler runs, and values it echoes are swapped back so the model never sees them.
func (r *Registry) Call(ctx context.Context, name string, args map[string]any) (contract.Result, error) {
	t, ok := r.byName[name]
	if !ok || t.Handler == nil {
		return contract.Result{}, fmt.Errorf("unknown tool %q", name)
	}
	if r.masker == nil {
		return t.Handler(ctx, args)
	}
	real, err := r.masker.UnmaskArgs(ctx, args)
	if err != nil {
		return contract.Result{}, errors.New("a protected value in the request could not be used")
	}
	// The in-memory MCP transport drops the caller's context, so a handler learns its owner from the
	// placeholders: the owner who masked a value is the user who gave it.
	pairs := map[string]string{}
	var owner, chat string
	if encoded, marshalErr := json.Marshal(args); marshalErr == nil {
		for _, h := range handleRE.FindAllString(string(encoded), -1) {
			if v, e := r.masker.Unmask(ctx, h); e == nil {
				if v.Text != "" {
					pairs[v.Text] = h
				}
				if owner != "" && owner != v.OwnerID {
					return contract.Result{}, errors.New("a protected value in the request could not be used")
				}
				owner, chat = v.OwnerID, v.ChatID
			}
		}
	}
	if scope, _ := masking.ScopeFrom(ctx); scope.OwnerID == "" && owner != "" {
		ctx = masking.WithScope(ctx, masking.Scope{OwnerID: owner, ChatID: chat})
	}
	result, err := t.Handler(ctx, real)
	result, err = scrub(result, err, pairs)
	return result, err
}

func scrub(result contract.Result, err error, pairs map[string]string) (contract.Result, error) {
	if len(pairs) == 0 {
		return result, err
	}
	swap := func(s string) string {
		for value, handle := range pairs {
			s = strings.ReplaceAll(s, value, handle)
		}
		return s
	}
	if err != nil {
		err = errors.New(swap(err.Error()))
	}
	if result.Data != nil {
		if encoded, e := json.Marshal(result.Data); e == nil {
			var clean any
			if json.Unmarshal([]byte(swap(string(encoded))), &clean) == nil {
				result.Data = clean
			}
		}
	}
	return result, err
}

var formToolNames = []string{"doenets_start_exam_lookup"}

// Tool implements a2ui.ToolLookup: it returns a connector tool that has a
// schema-driven form, and no other. It is the one allowlist behind both get_service_form and the form submit route, so a
// tool that is not listed can be neither shown as a form nor run from one.
func (r *Registry) Tool(name string) (contract.Tool, bool) {
	if !slices.Contains(formToolNames, name) {
		return contract.Tool{}, false
	}
	t, ok := r.byName[name]
	return t, ok && t.Handler != nil
}

// ServiceView is a service as discovery and the HTTP catalog show it, in one language.
type ServiceView struct {
	ID          string                   `json:"id"`
	Title       string                   `json:"title"`
	Summary     string                   `json:"summary"`
	Agency      string                   `json:"agency"`
	AgencyID    string                   `json:"agencyId"`
	Category    string                   `json:"category"`
	Kind        contract.ServiceKind     `json:"kind"`
	Connected   bool                     `json:"connected"`
	Inputs      []string                 `json:"inputs,omitempty"`
	HumanSteps  []contract.HumanStepKind `json:"humanSteps,omitempty"`
	OfficialURL string                   `json:"officialUrl"`
}

func (r *Registry) view(s contract.Service, language string) ServiceView {
	inputs := make([]string, 0, len(s.Inputs))
	for _, in := range s.Inputs {
		inputs = append(inputs, in.Label.In(language))
	}
	return ServiceView{
		ID: s.ID, Title: s.Title.In(language), Summary: s.Summary.In(language),
		Agency: r.agencies[s.AgencyID].Name.In(language), AgencyID: s.AgencyID,
		Category: s.Category, Kind: s.Kind, Connected: s.Connected,
		Inputs: inputs, HumanSteps: s.HumanSteps, OfficialURL: s.OfficialURL,
	}
}

// Query filters discovery. Need is free text in the user's words.
type Query struct {
	Need     string `json:"need,omitempty" jsonschema:"what the user wants to do, in their words"`
	Category string `json:"category,omitempty" jsonschema:"optional category id from the categories list"`
	Language string `json:"language,omitempty" jsonschema:"en, si or ta"`
}

type Discovery struct {
	Services   []ServiceView `json:"services"`
	Categories []string      `json:"categories"`
	Notice     string        `json:"notice"`
}

var stopWords = map[string]bool{"the": true, "and": true, "for": true, "how": true, "can": true, "get": true, "want": true, "need": true, "with": true, "what": true, "where": true, "who": true, "from": true, "about": true, "check": true, "find": true, "apply": true, "online": true, "service": true, "services": true, "government": true, "sri": true, "lanka": true, "lankan": true}

func needTerms(need string) []string {
	var terms []string
	for _, word := range strings.FieldsFunc(strings.ToLower(need), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '/' || r == '-' || r > 127)
	}) {
		if len([]rune(word)) >= 2 && !stopWords[word] {
			terms = append(terms, word)
		}
	}
	return terms
}

func (r *Registry) score(s contract.Service, terms []string) int {
	agency := r.agencies[s.AgencyID]
	text := " " + strings.ToLower(strings.Join([]string{s.Title.En, s.Title.Si, s.Title.Ta, s.Summary.En, agency.Name.En, agency.Name.Si, agency.Name.Ta, s.Category, s.AgencyID}, " ")) + " "
	keywords := " " + strings.ToLower(strings.Join(s.Keywords, " | ")) + " "
	score := 0
	for _, term := range terms {
		switch {
		case strings.Contains(keywords, " "+term+" ") || strings.Contains(keywords, " "+term) && len(term) >= 4:
			score += 3
		case strings.Contains(text, term) && (len(term) >= 4 || strings.Contains(text, " "+term+" ")):
			score++
		}
	}
	return score
}

// Discover lists services matching a need and category. Connected services come
// first; guidance-only services carry their official link.
func (r *Registry) Discover(q Query) (Discovery, error) {
	category := strings.ToLower(strings.TrimSpace(q.Category))
	if category != "" && !slices.Contains(Categories, category) {
		return Discovery{}, fmt.Errorf("unknown category %q; use one of: %s", q.Category, strings.Join(Categories, ", "))
	}
	if len(q.Need) > 500 {
		return Discovery{}, errors.New("need must be at most 500 characters")
	}
	terms := needTerms(q.Need)
	type scored struct {
		service contract.Service
		score   int
	}
	var matches []scored
	for _, s := range r.services {
		if category != "" && s.Category != category {
			continue
		}
		score := 0
		if len(terms) > 0 {
			if score = r.score(s, terms); score == 0 {
				continue
			}
		}
		matches = append(matches, scored{s, score})
	}
	slices.SortStableFunc(matches, func(a, b scored) int {
		if a.score != b.score {
			return b.score - a.score
		}
		if a.service.Connected != b.service.Connected {
			if a.service.Connected {
				return -1
			}
			return 1
		}
		return 0
	})
	out := Discovery{Services: []ServiceView{}, Categories: Categories}
	for _, m := range matches {
		out.Services = append(out.Services, r.view(m.service, q.Language))
	}
	switch {
	case len(out.Services) == 0:
		out.Notice = "No listed service matched. Ask the user to describe the need differently, or browse by category."
	default:
		out.Notice = "Connected services can be used through GOVAI tools. Services with connected false are guidance only: explain the steps and give the official link."
	}
	return out, nil
}

// Plan is a non-executing plan for one service.
type Plan struct {
	ServiceID   string                   `json:"serviceId"`
	Title       string                   `json:"title"`
	Agency      string                   `json:"agency"`
	Connected   bool                     `json:"connected"`
	Steps       []string                 `json:"steps"`
	Inputs      []string                 `json:"inputs,omitempty"`
	HumanSteps  []contract.HumanStepKind `json:"humanSteps,omitempty"`
	OfficialURL string                   `json:"officialUrl"`
	Notice      string                   `json:"notice"`
}

// Plan returns the service's steps from its metadata. Guidance-only services
// get generic steps and their official link; nothing is executed.
func (r *Registry) Plan(serviceID, task, language string) (Plan, error) {
	serviceID = strings.ToLower(strings.TrimSpace(serviceID))
	task = strings.TrimSpace(task)
	if task == "" || len(task) > 500 {
		return Plan{}, errors.New("task must contain 1 to 500 characters")
	}
	for _, s := range r.services {
		if s.ID != serviceID {
			continue
		}
		v := r.view(s, language)
		plan := Plan{ServiceID: s.ID, Title: v.Title, Agency: v.Agency, Connected: s.Connected, Inputs: v.Inputs, HumanSteps: s.HumanSteps, OfficialURL: s.OfficialURL}
		for _, step := range s.Steps {
			plan.Steps = append(plan.Steps, step.In(language))
		}
		if s.Connected {
			plan.Notice = "GOVAI can do this service. Only the steps above are performed, and the user completes any human steps."
		} else {
			if len(plan.Steps) == 0 {
				plan.Steps = []string{"Review the service information on the official site.", "Follow the official instructions there, or contact the agency through its official channels."}
			}
			plan.Notice = "GOVAI cannot do this service yet. Give the user the official link; do not claim GOVAI can complete it."
		}
		return plan, nil
	}
	return Plan{}, errors.New("unknown service id")
}

// Form returns the trusted A2UI form of a connected service, or metadata saying
// the service has none.
func (r *Registry) Form(ctx context.Context, serviceID string, args map[string]any) (contract.Result, error) {
	c, connected := r.owner[serviceID]
	if forms, ok := c.(contract.FormProvider); ok {
		return forms.ServiceForm(ctx, serviceID, args)
	}
	return contract.Result{Data: map[string]any{"serviceId": serviceID, "connected": connected, "actions": []any{}}}, nil
}
