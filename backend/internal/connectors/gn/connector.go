package gn

import (
	"context"

	"gov-ai/backend/internal/connectors/contract"
)

// Connector is the Grama Niladhari finder: officer names and contact numbers
// from the Ministry of Home Affairs portal.
type Connector struct {
	client *Client
}

// NewConnector wires the connector. A nil client gets the default official-site client.
func NewConnector(client *Client) *Connector {
	if client == nil {
		client = NewClient(nil)
	}
	return &Connector{client: client}
}

func (c *Connector) Agency() contract.Agency {
	return contract.Agency{
		ID:          "gn",
		Name:        contract.I18n{En: "Ministry of Home Affairs"},
		HomeURL:     "http://moha.gov.lk:8090/officerinfo/",
		AccessNotes: "Public officer portal, read live. No login, captcha or OTP. The portal is served over plain HTTP only, so nothing private is ever sent to it: only district and division names.",
	}
}

func (c *Connector) Services() []contract.Service {
	return []contract.Service{{
		ID: "gn-finder", AgencyID: "gn", Category: "identity", Kind: contract.KindLookup, Connected: true,
		Title:   contract.I18n{En: "Find your Grama Niladhari officer"},
		Summary: contract.I18n{En: "Find the Grama Niladhari officer of a GN division and their contact numbers, by district and Divisional Secretariat."},
		Steps: []contract.I18n{
			{En: "Find your district and Divisional Secretariat (DS division), for example on a utility bill or your NIC address."},
			{En: "Use gn_list_districts and gn_list_ds_divisions to get the official names."},
			{En: "Use gn_find_officer with the district and DS division, and optionally the GN division, to read the officer's name and phone numbers."},
		},
		OfficialURL: "http://moha.gov.lk:8090/officerinfo/",
		Keywords: []string{"grama niladhari", "grama niladari", "gn", "gn officer", "village officer", "certificate", "residence certificate",
			"character certificate", "gn division", "ds division", "divisional secretariat", "who is my gn", "gn contact"},
	}}
}

type divisionsArgs struct {
	District string `json:"district" jsonschema:"official district name, for example Colombo"`
}

type officerArgs struct {
	District   string `json:"district" jsonschema:"official district name, for example Colombo"`
	DSDivision string `json:"ds_division" jsonschema:"official Divisional Secretariat name from gn_list_ds_divisions, for example Colombo"`
	GNDivision string `json:"gn_division,omitempty" jsonschema:"optional GN division name or part of it, for example Aluthkade"`
}

func (c *Connector) Tools() []contract.Tool {
	return []contract.Tool{
		contract.NewTool("gn_list_districts", "List the districts of the official Grama Niladhari finder. Read-only.", func(ctx context.Context, _ struct{}) (any, error) {
			return c.client.ListDistricts(ctx)
		}),
		contract.NewTool("gn_list_ds_divisions", "List the Divisional Secretariat (DS) divisions of one district from the official Grama Niladhari finder. Read-only.", func(ctx context.Context, in divisionsArgs) (any, error) {
			return c.client.ListDivisions(ctx, in.District)
		}),
		contract.NewTool("gn_find_officer", "Find Grama Niladhari officers and their contact numbers by district and DS division, optionally narrowed to one GN division. Names must match the official lists. Read-only; never asks for an address, NIC or phone number.", func(ctx context.Context, in officerArgs) (any, error) {
			return c.client.FindOfficers(ctx, in.District, in.DSDivision, in.GNDivision)
		}),
	}
}
