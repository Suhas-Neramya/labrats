package aswesuma

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"gov-ai/backend/internal/connectors/contract"
)

const (
	agencyID   = "aswesuma"
	homeURL    = "https://www.wbb.gov.lk/"
	statusURL  = "https://iwms.wbb.gov.lk/household/search"
	nicPattern = `^(?:[0-9]{9}[VvXx]|[0-9]{12})$`
	refPattern = `^(?:HH-)?[0-9]{1,2}-[0-9]{1,2}-[0-9]{2}-[0-9]{2}-[0-9]{3}-[0-9]{5}$`
	// The agent passes the NIC as a placeholder; the registry unmasks it before the handler,
	// which validates the real value against nicPattern. A raw NIC never passes the schema.
	nicHandlePattern = `^⟦pii:nic:[0-9a-f]{32}⟧$`
	toolStatus       = "aswesuma_check_status"
	toolInfo         = "aswesuma_get_guidance"
	statusFound      = "An Aswesuma record was found. Its details are private and are not available to you."
	statusNone       = "No Aswesuma record was found for that number."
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
// The registry unmasks its arguments and supplies the owner from them.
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

func (*Adapter) Agency() contract.Agency {
	return contract.Agency{
		ID: agencyID, HomeURL: homeURL,
		Name: contract.I18n{
			En: "Welfare Benefits Board (Aswesuma)",
			Si: "සුභසාධන ප්‍රතිලාභ මණ්ඩලය (අස්වැසුම)",
			Ta: "நலன்புரி நன்மைகள் சபை (அஸ்வெசும)",
		},
		AccessNotes: "Status checks use the official household search over direct HTTP, one number at a time, for the user's own household.",
	}
}

func (*Adapter) Services() []contract.Service {
	return []contract.Service{{
		ID: "aswesuma-status", AgencyID: agencyID, Category: "welfare", Kind: contract.KindStatus, Connected: false, // fixtures are synthetic; set true once the portal markup is recorded and registered
		Title:   contract.I18n{En: "Check Aswesuma status"},
		Summary: contract.I18n{En: "Check whether your household is in the Aswesuma registry, and get the steps to update your details or appeal."},
		Inputs: []contract.InputSpec{
			{Name: "household_reference", Label: contract.I18n{En: "Household reference number"}, Sensitive: true},
			{Name: "nic", Label: contract.I18n{En: "Applicant or member NIC"}, Sensitive: true},
		},
		Steps: []contract.I18n{
			{En: "Have your household reference number or an applicant's NIC ready."},
			{En: "Search the official registry."},
			{En: "Read the status shown. To update details or appeal, ask the Divisional Secretariat or call 1924."},
		},
		OfficialURL: statusURL,
		Keywords:    []string{"aswesuma", "welfare", "benefit", "samurdhi", "subsidy", "appeal", "household", "status"},
	}}
}

func (c *Adapter) Tools() []contract.Tool {
	return []contract.Tool{{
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
		Type:                 "object",
		AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}},
		Required:             []string{"lookup_by"},
		Properties: map[string]*jsonschema.Schema{
			"lookup_by": {Type: "string", Enum: []any{"household_reference", "nic"}},
			"household_reference": {Type: "string", Pattern: refPattern,
				Extra: map[string]any{"x-govai-protected": "sensitive"}},
			"nic": {Type: "string", Pattern: nicHandlePattern,
				Extra: map[string]any{"x-govai-protected": "sensitive"}},
		},
	}
}

// checkStatus receives unmasked arguments. Errors never include
// the NIC or household reference.
func (c *Adapter) checkStatus(ctx context.Context, in map[string]any) (contract.Result, error) {
	by, _ := in["lookup_by"].(string)
	ref, _ := in["household_reference"].(string)
	nic, _ := in["nic"].(string)
	ref, nic = strings.TrimSpace(ref), strings.ToUpper(strings.TrimSpace(nic))

	var kind, value string
	switch {
	case ref != "" && nic != "":
		return contract.Result{}, errors.New("give either a household reference number or an NIC, not both")
	case by == "household_reference" && ref != "" && refRE.MatchString(ref):
		kind, value = "ref", ref
	case by == "nic" && nic != "" && nicRE.MatchString(nic):
		kind, value = "nic", nic
	default:
		return contract.Result{}, errors.New("lookup_by must be household_reference or nic, with a matching, correctly formatted value")
	}

	owner := ownerFrom(ctx)
	if owner == "" {
		return contract.Result{}, ErrNoOwner
	}
	if !c.limiter.allow(owner) {
		return contract.Result{}, ErrRateLimited
	}
	out, err := c.client.Search(ctx, kind, value)
	if err != nil {
		return contract.Result{}, err
	}
	if !out.Found {
		return contract.Result{Data: map[string]any{"found": false, "message": statusNone}}, nil
	}
	return contract.Result{Data: map[string]any{"found": true, "message": statusFound}}, nil
}

func guidance(context.Context, map[string]any) (contract.Result, error) {
	return contract.Result{Data: map[string]any{"message": "Updating details or appealing an Aswesuma decision is done on paper: get the appeal, objection or B form from the Divisional Secretariat Welfare Benefits Information Unit. Hotline 1924. Check " + homeURL + " for the current notice and dates."}}, nil
}
