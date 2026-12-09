package aswesuma

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"gov-ai/backend/internal/a2ui"
)

const (
	agencyID    = "aswesuma"
	homeURL     = "https://www.wbb.gov.lk/"
	statusURL   = "https://iwms.wbb.gov.lk/household/search"
	nicPattern  = `^(?:[0-9]{9}[VvXx]|[0-9]{12})$`
	refPattern  = `^(?:HH-)?[0-9]{1,2}-[0-9]{1,2}-[0-9]{2}-[0-9]{2}-[0-9]{3}-[0-9]{5}$`
	toolStatus  = "aswesuma_check_status"
	toolInfo    = "aswesuma_get_guidance"
	statusFound = "Aswesuma record found. The details are shown to the user in the app; they are not available to you."
	statusNone  = "No Aswesuma record was found for that number."
)

var (
	nicRE = regexp.MustCompile(nicPattern)
	refRE = regexp.MustCompile(refPattern)
)

// Adapter is the Aswesuma (Welfare Benefits Board) connector.
//
// Privacy: the portal answers for anyone's NIC or household number, and its
// public lists show third parties' data. This tool only runs when the user
// starts it from their own request and checks one number per call. It never
// returns names, addresses or bank details, and never lists households.
// Register it only once the dispatcher masks its arguments (T02).
type Adapter struct {
	client  *Client
	limiter *limiter
}

func New(client *Client) *Adapter {
	if client == nil {
		client = NewClient(nil)
	}
	return &Adapter{client: client, limiter: newLimiter(5, time.Minute)}
}

func (*Adapter) Agency() Agency {
	return Agency{ID: agencyID, Home: homeURL, Name: I18n{
		"en": "Welfare Benefits Board (Aswesuma)",
		"si": "සුභසාධන ප්‍රතිලාභ මණ්ඩලය (අස්වැසුම)",
		"ta": "நலன்புரி நன்மைகள் சபை (அஸ்வெசும)",
	}}
}

func (*Adapter) Services() []Service {
	return []Service{
		{
			ID: "aswesuma.status", AgencyID: agencyID, Kind: StatusKind, Connected: true,
			Title: I18n{"en": "Check Aswesuma status"},
			Inputs: []InputSpec{
				{Name: "lookup_by", Required: true, Label: I18n{"en": "Look up by"}},
				{Name: "household_reference", Label: I18n{"en": "Household reference number"}, Protected: "sensitive"},
				{Name: "nic", Label: I18n{"en": "Applicant or member NIC"}, Protected: "sensitive"},
			},
			Steps: []I18n{
				{"en": "Have your household reference number or an applicant's NIC ready."},
				{"en": "Search the official registry."},
				{"en": "Read the status shown. If it looks wrong, ask the Divisional Secretariat or call 1924 about appeals."},
			},
			OfficialURL: statusURL,
		},
		{
			ID: "aswesuma.update_appeal", AgencyID: agencyID, Kind: InfoKind, Connected: false,
			Title: I18n{"en": "Update details or appeal"},
			Steps: []I18n{
				{"en": "Update and appeal forms are paper forms from the Divisional Secretariat Welfare Benefits Information Unit."},
				{"en": "Call the hotline 1924 and check wbb.gov.lk for the current notice and dates."},
			},
			OfficialURL: homeURL,
		},
	}
}

func (c *Adapter) Tools() []Tool {
	return []Tool{{
		Name:        toolStatus,
		Description: "Check whether a household is in the Aswesuma registry, by household reference number or NIC (exactly one). Only for the user's own household, started by the user. Private details go to the user's screen only.",
		InputSchema: statusSchema(),
		Handler:     c.checkStatus,
	}, {
		Name:        toolInfo,
		Description: "How to update details or appeal an Aswesuma decision, with the hotline and official link. Does not state deadlines.",
		InputSchema: &jsonschema.Schema{Type: "object"},
		Handler:     guidance,
	}}
}

func statusSchema() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type:     "object",
		Required: []string{"lookup_by"},
		Properties: map[string]*jsonschema.Schema{
			"lookup_by": {Type: "string", Enum: []any{"household_reference", "nic"}},
			"household_reference": {Type: "string", Pattern: refPattern,
				Extra: map[string]any{"x-govai-protected": "sensitive"}},
			"nic": {Type: "string", Pattern: nicPattern,
				Extra: map[string]any{"x-govai-protected": "sensitive"}},
		},
	}
}

// checkStatus receives unmasked arguments (Contract 3). Errors never include
// the NIC or household reference.
func (c *Adapter) checkStatus(ctx context.Context, in map[string]any) (Result, error) {
	by, _ := in["lookup_by"].(string)
	ref, _ := in["household_reference"].(string)
	nic, _ := in["nic"].(string)
	ref, nic = strings.TrimSpace(ref), strings.ToUpper(strings.TrimSpace(nic))

	var kind, value string
	switch {
	case ref != "" && nic != "":
		return Result{}, errors.New("give either a household reference number or an NIC, not both")
	case by == "household_reference" && ref != "" && refRE.MatchString(ref):
		kind, value = "ref", ref
	case by == "nic" && nic != "" && nicRE.MatchString(nic):
		kind, value = "nic", nic
	default:
		return Result{}, errors.New("lookup_by must be household_reference or nic, with a matching, correctly formatted value")
	}

	owner := ownerFrom(ctx)
	if owner == "" {
		return Result{}, ErrNoOwner
	}
	if !c.limiter.allow(owner) {
		return Result{}, ErrRateLimited
	}
	out, err := c.client.Search(ctx, kind, value)
	if err != nil {
		return Result{}, err
	}
	if !out.Found {
		return Result{Summary: statusNone}, nil
	}
	surface, err := resultSurface(out)
	if err != nil {
		return Result{}, err
	}
	return Result{Summary: statusFound, Surface: surface}, nil
}

func guidance(context.Context, map[string]any) (Result, error) {
	return Result{Summary: "Updating details or appealing an Aswesuma decision is done on paper: get the appeal, objection or B form from the Divisional Secretariat Welfare Benefits Information Unit. Hotline 1924. Check " + homeURL + " for the current notice and dates."}, nil
}

func resultSurface(out Outcome) ([]json.RawMessage, error) {
	s, err := a2ui.NewSurface("aswesuma_status")
	if err != nil {
		return nil, err
	}
	ids := []string{"title"}
	s.Add(a2ui.Heading("title", "Aswesuma status"))
	for i, f := range out.Fields {
		id := fmt.Sprintf("f%d", i)
		s.Add(a2ui.Text(id, f.Label+": "+f.Value, "body"))
		ids = append(ids, id)
	}
	s.Add(a2ui.Text("next", "If this looks wrong, ask your Divisional Secretariat about appeals or call 1924. Check "+homeURL+" for the current notice.", "caption"))
	ids = append(ids, "next")
	s.Add(a2ui.Column("root", ids))
	return s.Messages()
}
