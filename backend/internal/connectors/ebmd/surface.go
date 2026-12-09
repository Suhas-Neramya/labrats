package ebmd

import (
	"encoding/json"

	"gov-ai/backend/internal/a2ui"
)

// ResultSurface is the private result card, shown to the UI only. It holds the
// Request ID; the agent only gets the job summary. The official portal is
// linked as guidance: the payment link arrives by SMS after officer approval.
func ResultSurface(requestID string) ([]json.RawMessage, error) {
	s, err := a2ui.NewSurface("ebmd_result")
	if err != nil {
		return nil, err
	}
	s.Add(
		a2ui.Heading("title", "Certificate request submitted"),
		a2ui.Text("id", "Request ID: "+requestID, "body"),
		a2ui.Text("next", "An officer will check availability and approve your request. The Registrar General's Department will then text a payment link to the phone you verified. Pay only on the official page that link opens.", "body"),
		a2ui.Text("link", "Official portal: ["+OfficialURL+"]("+OfficialURL+")", "caption"),
		a2ui.Column("root", []string{"title", "id", "next", "link"}),
	)
	return s.Messages()
}
