package slbfe

import (
	"context"

	"gov-ai/backend/internal/connectors/contract"
)

// Connector is the SLBFE licensed-agency search: it checks the public register of
// foreign employment agencies. Nothing is submitted beyond public search criteria.
type Connector struct {
	client *Client
}

// NewConnector wires the connector. A nil client gets the default official client.
func NewConnector(client *Client) *Connector {
	if client == nil {
		client = NewClient(nil)
	}
	return &Connector{client: client}
}

func (c *Connector) Agency() contract.Agency {
	return contract.Agency{
		ID:          "slbfe",
		Name:        contract.I18n{En: "Sri Lanka Bureau of Foreign Employment"},
		HomeURL:     "https://www.slbfe.lk/",
		AccessNotes: "The public register of licensed agencies, searched live over HTTPS. No login, captcha or personal data. Migrant worker registration and complaints are not connected.",
	}
}

func (c *Connector) Services() []contract.Service {
	return []contract.Service{{
		ID: "slbfe-agency-search", AgencyID: "slbfe", Category: "employment", Kind: contract.KindLookup, Connected: true,
		Title:   contract.I18n{En: "Licensed foreign employment agency search"},
		Summary: contract.I18n{En: "Check whether a foreign employment agency is on the SLBFE register, with its licence number, contact details and licence expiry date."},
		Steps: []contract.I18n{
			{En: "Search the register by licence number, agency name, address or district."},
			{En: "Check the licence status and expiry date in the result."},
			{En: "Confirm with SLBFE before paying any agency, and never pay one that is not listed as valid."},
		},
		OfficialURL: "https://applications.slbfe.lk/feb/la/la_main.asp?&LID=1",
		Keywords:    []string{"abroad", "foreign employment", "agency", "licence", "license", "licensed", "job", "overseas", "migrant", "recruitment", "manpower", "scam", "fraud"},
	}}
}

func (c *Connector) Tools() []contract.Tool {
	return []contract.Tool{
		contract.NewTool("slbfe_search_agencies", "Search the official SLBFE register of licensed foreign employment agencies by exactly one of: licence number, part of the agency name, part of the address, or district. Returns each match's licence number, contact details, expiry date and status. Only status valid means the licence is current. A search with no match does not prove an agency is unlicensed.", func(ctx context.Context, in Search) (any, error) {
			return c.client.SearchAgencies(ctx, in)
		}),
	}
}
