package drp

import (
	"context"

	"gov-ai/backend/internal/connectors/contract"
)

// Connector is the Department for Registration of Persons connector: public NIC
// requirements, other services and forms from drp.gov.lk.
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
		ID:          "drp",
		Name:        contract.I18n{En: "Department for Registration of Persons"},
		HomeURL:     "https://drp.gov.lk/",
		AccessNotes: "Public pages of the official site, read live. No login, captcha or OTP. Applications are made in person through a certifying officer; nothing is submitted here.",
	}
}

// firstNICSteps are copied from the "Obtaining National Identity Card for the
// first time" tab of https://drp.gov.lk/en/normal.php, checked on 2026-12-09.
// TestPlanStepsMatchOfficialPage checks them against the saved page.
var firstNICSteps = []contract.I18n{
	{En: "Who must apply: every person who is a citizen of Sri Lanka and who has attained or attains the age of 15 years shall apply for a National Identity card."},
	{En: "Submit the application through the certifying officer: school applicants through the Principal or Parivenadhipathi; estate residents through the Estate Superintendent; other applicants through the Grama Niladhari of the area of residence (counter signature of the Divisional Secretary is mandatory)."},
	{En: "Document: duly completed application (Form D.R.P/1,7,8)."},
	{En: "Document: birth certificate or extract of the birth registry certified by the Additional District Registrar."},
	{En: "Document: ICAO standard photograph obtained within 06 month period."},
	{En: "Document: receipt of payment of application fee. The fees can be paid through the certifying officers certifying the application. The fee for issuance of National Identity card for the first time is Rs.200 (DRP fee table for the one day service)."},
	{En: "Normal service: the National Identity Card is issued to the applicant by post."},
	{En: "One day service: visit the Head Office in Battaramulla or Galle Provincial office with the completed application and the originals of the documents. At the Head Office it is Terminal D on the 9th floor, between 7.30 am to 12.30 pm. The one day service fee is Rs.2000."},
	{En: "Some applicants need more documents (no birth certificate, born abroad, dual citizenship, clergy, late application, husband's name). Read the full official list with drp_get_nic_requirements; it also covers a lost NIC, an amendment, dual citizens and the one day service."},
}

func (c *Connector) Services() []contract.Service {
	return []contract.Service{{
		ID: "drp-nic-info", AgencyID: "drp", Category: "identity", Kind: contract.KindInfo, Connected: true,
		Title:       contract.I18n{En: "NIC requirements and one-day service"},
		Summary:     contract.I18n{En: "Requirements, fees, forms and one-day service rules for a National Identity Card: first NIC, lost NIC, amendment and dual citizens."},
		Steps:       firstNICSteps,
		OfficialURL: "https://drp.gov.lk/en/normal.php",
		Keywords: []string{"nic", "identity card", "national identity", "id card", "one-day", "one day", "photo", "icao", "new nic",
			"lost nic", "lost identity card", "amend nic", "nic amendment", "dual citizen", "nic form", "drp", "translation"},
	}}
}

type languageArgs struct {
	Language string `json:"language,omitempty" jsonschema:"en, si or ta; default en"`
}

type requirementsArgs struct {
	Service  string `json:"service" jsonschema:"first-time, lost, amendment, dual-citizen or one-day"`
	Language string `json:"language,omitempty" jsonschema:"en, si or ta; default en"`
}

func (c *Connector) Tools() []contract.Tool {
	return []contract.Tool{
		contract.NewTool("drp_list_nic_services", "List the ways to obtain a National Identity Card from the official DRP site (first time, lost, amendment, dual citizens, one day service). Read-only.", func(ctx context.Context, in languageArgs) (any, error) {
			return c.client.ListNICServices(ctx, in.Language)
		}),
		contract.NewTool("drp_get_nic_requirements", "Read the official requirements for one NIC service: who certifies the application, fees, documents to submit, extra documents and how the card is issued. Service is first-time, lost, amendment, dual-citizen or one-day. Read-only; never asks for an NIC number.", func(ctx context.Context, in requirementsArgs) (any, error) {
			return c.client.NICRequirements(ctx, in.Service, in.Language)
		}),
		contract.NewTool("drp_list_other_services", "Read the official DRP 'other services': English translation of an NIC, number verification letters, NICs of deceased persons and similar. Read-only.", func(ctx context.Context, in languageArgs) (any, error) {
			return c.client.OtherServices(ctx, in.Language)
		}),
		contract.NewTool("drp_list_forms", "List the official DRP downloadable forms, guidelines and acts with their links, such as the NIC application form D.R.P/1,7,8. Read-only.", func(ctx context.Context, in languageArgs) (any, error) {
			return c.client.ListForms(ctx, in.Language)
		}),
	}
}
