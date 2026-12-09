package dmc

import (
	"context"

	"gov-ai/backend/internal/connectors/contract"
)

// Connector is the Disaster Management Centre connector: public warnings and
// news from the official RSS feeds.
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
		ID:          "dmc",
		Name:        contract.I18n{En: "Disaster Management Centre", Si: "ආපදා කළමනාකරණ මධ්‍යස්ථානය", Ta: "பேரிடர் முகாமைத்துவ நிலையம்"},
		HomeURL:     "https://www.dmc.gov.lk/",
		AccessNotes: "Public RSS feeds of the official DMC site, read live with no login. The DMC hotline is 117.",
	}
}

func (c *Connector) Services() []contract.Service {
	return []contract.Service{{
		ID: "dmc-warnings", AgencyID: "dmc", Category: "safety", Kind: contract.KindInfo, Connected: true,
		Title:   contract.I18n{En: "Disaster and weather warnings"},
		Summary: contract.I18n{En: "Read the DMC's current emergency warnings and its latest news and situation updates, optionally for one district, with official links."},
		Steps: []contract.I18n{
			{En: "Ask for DMC warnings or updates, optionally for one district such as Colombo or Kandy."},
			{En: "Read the items as the DMC publishes them, with their dates."},
			{En: "Open the official link for the full notice, and call 117 in an emergency."},
		},
		OfficialURL: "https://www.dmc.gov.lk/",
		Keywords:    []string{"disaster", "flood", "landslide", "warning", "weather", "cyclone", "rain", "emergency", "dmc", "situation report", "evacuation", "district"},
	}}
}

func (c *Connector) Tools() []contract.Tool {
	return []contract.Tool{
		contract.NewTool("dmc_list_warnings", "List current emergency warnings from the official Disaster Management Centre RSS feed in the feed order, each with its title, date and official link. Optional district filters to items that mention it. An empty list never means an area is safe.", func(ctx context.Context, in Request) (any, error) {
			return c.client.Warnings(ctx, in)
		}),
		contract.NewTool("dmc_list_updates", "List the latest Disaster Management Centre news, situation reports and public advisories from its official News & Events RSS feed in the feed order, with official links. Optional district filters to items that mention it.", func(ctx context.Context, in Request) (any, error) {
			return c.client.Updates(ctx, in)
		}),
	}
}
