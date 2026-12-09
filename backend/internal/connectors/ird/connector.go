package ird

import (
	"context"

	"gov-ai/backend/internal/connectors/contract"
)

// Connector is the Inland Revenue Department connector: public news, guides and
// published due dates. RAMIS (TIN registration and returns) needs the taxpayer's
// own login and stays a guidance-only inventory entry.
type Connector struct {
	client *Client
}

// NewConnector wires the connector; a nil client reads the official site.
func NewConnector(client *Client) *Connector {
	if client == nil {
		client = NewClient(nil)
	}
	return &Connector{client: client}
}

func (c *Connector) Agency() contract.Agency {
	return contract.Agency{
		ID:          "ird",
		Name:        contract.I18n{En: "Inland Revenue Department", Si: "දේශීය ආදායම් දෙපාර්තමේන්තුව", Ta: "உள்நாட்டு இறைவரித் திணைக்களம்"},
		HomeURL:     "https://www.ird.gov.lk/",
		AccessNotes: "Public pages of the official IRD site, read live with no login. RAMIS e-services (TIN registration, returns and payments) need the taxpayer's own login and are not connected.",
	}
}

func (c *Connector) Services() []contract.Service {
	return []contract.Service{{
		ID: "ird-guides", AgencyID: "ird", Category: "tax", Kind: contract.KindInfo, Connected: true,
		Title:   contract.I18n{En: "Tax guides, notices and filing deadlines"},
		Summary: contract.I18n{En: "Read the IRD's latest news and notices, its public tax guides and the return filing and payment due dates it publishes, with official links."},
		Steps: []contract.I18n{
			{En: "Ask for IRD notices, guides or due dates, optionally for one tax such as VAT or income tax."},
			{En: "Read the items as the IRD publishes them, with their dates."},
			{En: "Open the official link for the full notice, guide or tax calendar."},
		},
		OfficialURL: "https://www.ird.gov.lk/",
		Keywords:    []string{"tax", "income tax", "vat", "paye", "apit", "sscl", "wht", "return", "deadline", "due date", "tax calendar", "notice", "guide", "ird", "inland revenue"},
	}}
}

func (c *Connector) Tools() []contract.Tool {
	return []contract.Tool{
		contract.NewTool("ird_list_notices", "List the latest news and notices from the official Inland Revenue Department site, newest first, each with its heading, date as shown and official link. Optional query filters by words, such as VAT or income tax.", func(ctx context.Context, in Request) (any, error) {
			return c.client.Notices(ctx, in)
		}),
		contract.NewTool("ird_list_guides", "List public IRD tax guides and quick guides (filing returns online, registration, paying taxes, refunds, tax types) with official links, as the IRD home page and Quick Guides page list them.", func(ctx context.Context, in Request) (any, error) {
			return c.client.Guides(ctx, in)
		}),
		contract.NewTool("ird_get_deadlines", "Read the return filing and payment due dates exactly as the IRD's Upcoming Due Dates page publishes them, plus links to the official tax calendar documents. Never calculates a date; past is true when a published date has already passed. Read the notice before answering.", func(ctx context.Context, in Request) (any, error) {
			return c.client.Deadlines(ctx, in)
		}),
	}
}
