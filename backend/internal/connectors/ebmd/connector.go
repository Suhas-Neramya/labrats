// Package ebmd is the eBMD certificate copy connector: a request for a
// certified copy of a birth, marriage or death certificate, made on the
// Registrar General's Department portal through the browser worker.
//
// The job ends at "submitted, awaiting officer approval". The Department then
// texts a payment link; GOVAI never sees it and links the official portal as
// guidance only, so there is no payment_handoff step.
package ebmd

import (
	"context"
	"errors"
	"net/http"
	"time"

	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/connectors/contract"
	"gov-ai/backend/internal/jobs"
	"gov-ai/backend/internal/masking"
)

const (
	AgencyID    = "ebmd"
	ServiceID   = "ebmd-certificate-copy"
	ToolRequest = "ebmd_request_certificate"
	OfficialURL = "https://online.ebmd.rgd.gov.lk/"
)

type Connector struct {
	jobs    *jobs.Manager
	limiter *PINLimiter
	now     func() time.Time
}

// NewConnector registers the certificate flow with the job manager. workerURL
// is the browser worker's loopback address. now and limiter may be nil.
func NewConnector(manager *jobs.Manager, workerURL string, now func() time.Time, limiter *PINLimiter) *Connector {
	if now == nil {
		now = time.Now
	}
	if limiter == nil {
		limiter = NewPINLimiter(now)
	}
	manager.Register(ServiceID, flow{newWorker(workerURL, nil)})
	return &Connector{jobs: manager, limiter: limiter, now: now}
}

func (*Connector) Agency() contract.Agency {
	return contract.Agency{
		ID: AgencyID, Name: contract.I18n{En: "Registrar General's Department (eBMD)"}, HomeURL: OfficialURL,
		AccessNotes: "Requests are made on the official portal through the browser worker. The user types the PIN the portal texts and confirms before anything is submitted.",
	}
}

func (*Connector) Services() []contract.Service {
	return []contract.Service{{
		ID: ServiceID, AgencyID: AgencyID, Category: "civil-registration", Kind: contract.KindApplication,
		Connected: false, // fixtures mimic the portal; set true after the live check from a Sri Lankan network
		Title:     contract.I18n{En: "Certified copy of a birth, marriage or death certificate"},
		Summary:   contract.I18n{En: "Request a certified copy online. An officer reviews the request, then an SMS payment link is sent."},
		Inputs: []contract.InputSpec{
			{Name: "nic", Label: contract.I18n{En: "Your NIC"}, Sensitive: true},
			{Name: "phone_number", Label: contract.I18n{En: "Your mobile number"}, Sensitive: true},
		},
		HumanSteps: []contract.HumanStepKind{contract.StepOTP, contract.StepConfirm},
		Steps: []contract.I18n{
			{En: "Gather the certificate details: registration district, DS division, date and names."},
			{En: "Fill in the form. Your NIC and phone number go straight to GOVAI, not to the assistant."},
			{En: "Type the PIN the portal texts to your phone."},
			{En: "Check the summary and confirm the request."},
			{En: "An officer at the Registrar General's Department checks availability and approves the request."},
			{En: "The Department texts you a payment link. Pay only on the official page it opens."},
		},
		OfficialURL: OfficialURL,
		Keywords:    []string{"birth certificate", "marriage certificate", "death certificate", "certificate copy", "certified copy", "registrar", "ebmd"},
	}}
}

func (c *Connector) Tools() []contract.Tool {
	tool := contract.NewTool(ToolRequest, "Start a request for a certified copy of a birth, marriage or death certificate on the official eBMD portal. Only the person can start it, by submitting the form from get_service_form with this tool; the agent cannot call it. The job asks the person for the texted PIN and for a final confirmation, then ends at submitted, awaiting officer approval.", c.request)
	props := tool.InputSchema.Properties
	props["certificate_type"].Title, props["certificate_type"].Enum = "Certificate type", []any{"Birth", "Marriage", "Death"}
	props["delivery_type"].Title, props["delivery_type"].Enum = "Delivery type", []any{"Collect", "Speed Post"}
	props["requester_name"].Title, props["requester_name"].Pattern = "Your name", namePattern
	props["nic"].Title, props["nic"].Pattern, props["nic"].Extra = "Your NIC", nicPattern, map[string]any{a2ui.ProtectedKeyword: "sensitive"}
	props["phone_number"].Title, props["phone_number"].Pattern, props["phone_number"].Extra = "Your mobile number", phonePattern, map[string]any{a2ui.ProtectedKeyword: "sensitive"}
	props["registered_district"].Title = "Registration district"
	props["registered_ds"].Title = "Registration DS division"
	props["event_date"].Title, props["event_date"].Format = "Date of the event", "date"
	props["person_name"].Title = "Name on the certificate"
	props["gender"].Title, props["gender"].Enum = "Gender", []any{"Male", "Female"}
	props["mother_name"].Title = "Mother's name"
	props["male_name"].Title = "Groom's name"
	props["female_name"].Title = "Bride's name"
	props["collection_district"].Title = "Collection district"
	props["collection_ds"].Title = "Collection DS division"
	props["address_line1"].Title = "Address"
	props["city"].Title = "City"
	props["delivery_district"].Title = "Delivery district"
	props["delivery_ds"].Title = "Delivery DS division"
	tool.InputSchema.Extra = map[string]any{a2ui.StepsKeyword: []map[string]any{
		{"title": "Your details", "fields": []string{"requester_name", "nic", "phone_number"}},
		{"title": "The certificate", "fields": []string{"certificate_type", "registered_district", "registered_ds", "event_date", "person_name", "gender", "mother_name", "male_name", "female_name"}},
		{"title": "Delivery", "fields": []string{"delivery_type", "collection_district", "collection_ds", "address_line1", "city", "delivery_district", "delivery_ds"}},
	}}
	return []contract.Tool{tool}
}

func userError(status int, message string) error {
	return &a2ui.UserError{Status: status, Message: message}
}

// request starts the certificate job. It runs only for a submitted form: Send
// PIN makes the portal text a number, so the person starts it themselves and
// it is limited per owner and per phone.
func (c *Connector) request(ctx context.Context, in Input) (any, error) {
	if !a2ui.FromForm(ctx) {
		return nil, errors.New("this request can only be started by the person, from the form shown by get_service_form for " + ToolRequest)
	}
	owner := ownerOf(ctx)
	if owner == "" {
		return nil, userError(http.StatusUnauthorized, "A session is required.")
	}
	if err := in.Validate(c.now()); err != nil {
		return nil, userError(http.StatusUnprocessableEntity, err.Error())
	}
	if err := c.limiter.Allow(owner, in.Phone); err != nil {
		return nil, userError(http.StatusTooManyRequests, err.Error())
	}
	job, err := c.jobs.Start(ctx, owner, ServiceID, in)
	if err != nil {
		c.limiter.Undo(owner, in.Phone) // no PIN was sent, so the attempt does not count
	}
	var public *jobs.Error
	if errors.As(err, &public) {
		return nil, userError(public.Status, public.Message)
	}
	if err != nil {
		return nil, err
	}
	return a2ui.Outcome{Summary: "Request started. The person is asked for the PIN texted to their phone, then to confirm.", LookupID: job.ID}, nil
}

func ownerOf(ctx context.Context) string {
	scope, _ := masking.ScopeFrom(ctx)
	return scope.OwnerID
}
