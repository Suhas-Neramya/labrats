package moe

import (
	"context"

	"gov-ai/backend/internal/connectors/contract"
)

// Connector exposes Ministry of Education circulars and notices.
type Connector struct {
	client *Client
}

// NewConnector wires the connector. A nil client gets the default moe.gov.lk client.
func NewConnector(client *Client) *Connector {
	if client == nil {
		client = NewClient(nil)
	}
	return &Connector{client: client}
}

func (c *Connector) Agency() contract.Agency {
	return contract.Agency{
		ID:          "moe",
		Name:        contract.I18n{En: "Ministry of Education"},
		HomeURL:     "https://moe.gov.lk/en/",
		AccessNotes: "Public circulars read live from the ministry's website over HTTPS. No login, captcha or personal data.",
	}
}

func (c *Connector) Services() []contract.Service {
	return []contract.Service{{
		ID: "moe-circulars", AgencyID: "moe", Category: "education", Kind: contract.KindInfo, Connected: true,
		Title:   contract.I18n{En: "Ministry of Education circulars and notices"},
		Summary: contract.I18n{En: "Latest circulars and notices, including Grade 1 admission circulars, searchable, with links to the official PDFs in Sinhala, Tamil and English."},
		Steps: []contract.I18n{
			{En: "Search the circulars by topic, or list the latest ones."},
			{En: "Give the user the circular's number, date and official PDF link."},
		},
		OfficialURL: "https://moe.gov.lk/en/",
		Keywords:    []string{"circular", "circulars", "school", "grade 1", "admission", "teacher", "notice", "ministry of education", "pdf"},
	}}
}

func (c *Connector) Tools() []contract.Tool {
	return []contract.Tool{
		contract.NewTool("moe_list_circulars", "List Ministry of Education circulars, newest first, each with its number, issue date and official PDF links by language. Optionally search by words in the title. Titles are published in Sinhala, English or Tamil.", func(ctx context.Context, in struct {
			Query string `json:"query,omitempty" jsonschema:"optional words to search in circular titles, such as grade 1 admission"`
			Limit int    `json:"limit,omitempty" jsonschema:"1 to 20; defaults to 10"`
			Page  int    `json:"page,omitempty" jsonschema:"page number from 1; defaults to 1"`
		}) (any, error) {
			return c.client.List(ctx, in.Query, in.Limit, in.Page)
		}),
	}
}
