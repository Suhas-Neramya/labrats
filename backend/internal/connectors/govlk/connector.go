package govlk

import (
	"context"

	"gov-ai/backend/internal/connectors/contract"
)

// Connector exposes the gov.lk service directory and e-services list, so the
// agent can give official links for services GOVAI has not connected.
type Connector struct {
	client *Client
}

// NewConnector wires the connector. A nil client gets the default gov.lk client.
func NewConnector(client *Client) *Connector {
	if client == nil {
		client = NewClient(nil)
	}
	return &Connector{client: client}
}

func (c *Connector) Agency() contract.Agency {
	return contract.Agency{
		ID:          "govlk",
		Name:        contract.I18n{En: "gov.lk (Government Information Centre)"},
		HomeURL:     "https://www.gov.lk/",
		AccessNotes: "Public pages of the official portal, read live over HTTPS. No login, captcha or personal data.",
	}
}

func (c *Connector) Services() []contract.Service {
	return []contract.Service{{
		ID: "govlk-directory", AgencyID: "govlk", Category: "directory", Kind: contract.KindInfo, Connected: true,
		Title:   contract.I18n{En: "Government service directory"},
		Summary: contract.I18n{En: "Browse the gov.lk service directory by category and the list of government e-services, with each service's official link."},
		Steps: []contract.I18n{
			{En: "List the gov.lk categories, or search the e-services list for the service."},
			{En: "Read the services in a category."},
			{En: "Give the user the official link for the service."},
		},
		OfficialURL: "https://www.gov.lk/government/eservices",
		Keywords:    []string{"directory", "e-services", "eservices", "online services", "government services", "department", "official website", "link"},
	}}
}

type languageArg struct {
	Language string `json:"language,omitempty" jsonschema:"en, si or ta; defaults to en"`
}

func (c *Connector) Tools() []contract.Tool {
	return []contract.Tool{
		contract.NewTool("govlk_list_categories", "List the service categories of the official gov.lk directory, with their ids. Use an id with govlk_list_services.", func(ctx context.Context, in languageArg) (any, error) {
			return c.client.ListCategories(ctx, in.Language)
		}),
		contract.NewTool("govlk_list_services", "List the government services gov.lk lists under one category, with each service's official link. Optionally filter by words in the title or description.", func(ctx context.Context, in struct {
			Category string `json:"category" jsonschema:"gov.lk category id from govlk_list_categories, such as cizreg"`
			Query    string `json:"query,omitempty" jsonschema:"optional words to match in the title or description"`
			Language string `json:"language,omitempty" jsonschema:"en, si or ta; defaults to en"`
			Limit    int    `json:"limit,omitempty" jsonschema:"1 to 100; defaults to 25"`
		}) (any, error) {
			return c.client.ListServices(ctx, in.Category, in.Query, in.Language, in.Limit)
		}),
		contract.NewTool("govlk_list_eservices", "Search the official gov.lk list of government e-services and return each match's official link. Use it when the user asks about a service no other GOVAI tool covers: give the official link and do not claim GOVAI can complete the service.", func(ctx context.Context, in struct {
			Query    string `json:"query,omitempty" jsonschema:"optional words to match in the title or description, such as police clearance"`
			Language string `json:"language,omitempty" jsonschema:"en, si or ta; defaults to en"`
			Limit    int    `json:"limit,omitempty" jsonschema:"1 to 100; defaults to 25"`
		}) (any, error) {
			return c.client.ListEServices(ctx, in.Query, in.Language, in.Limit)
		}),
	}
}
