package ebmd

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"gov-ai/backend/internal/connectors/contract"
	"gov-ai/backend/internal/jobs"
)

const (
	doneSummary = "Request submitted. It is awaiting officer approval; the Registrar General's Department will text a payment link."
	otpWait     = "Waiting for the person to type the PIN the portal texted to their phone."
	confirmWait = "Waiting for the person to confirm the request before it is submitted."
)

var (
	rePIN       = regexp.MustCompile(`^[A-Za-z0-9]{6}$`)
	reRequestID = regexp.MustCompile(`^[A-Z0-9-]{4,40}$`)
)

// flow is the jobs.Flow for the certificate copy. The job keeps only the
// worker's job ID; the request itself was sent once and is not stored here.
type flow struct{ w *worker }

type state struct {
	WorkerID string `json:"workerId"`
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}

func portalFailure(message string) string {
	return message + " You can use the official portal instead: " + OfficialURL
}

// failed ends the job. Only a failure that says nothing was submitted may tell the agent so; after the
// confirm click the portal may have filed the request, so the summary stays neutral.
func failed(message string) jobs.Update {
	summary := "The request failed and may or may not have been filed; the person should check the official portal: " + message
	if strings.Contains(message, "Nothing was submitted") {
		summary = "The request ended without being submitted: " + message
	}
	return jobs.Update{Status: jobs.Failed, Progress: contract.I18n{En: message}, Summary: summary}
}

// update maps the worker's job to Contract 2. Only text the site script wrote
// reaches the job: it never holds the PIN, the NIC or a name.
func update(j workerJob) jobs.Update {
	progress := contract.I18n{En: j.Message}
	switch j.Status {
	case "running":
		return jobs.Update{Status: jobs.Running, Progress: progress, Summary: "The request is running on the official portal."}
	case "needs_input":
		if j.Pending != nil {
			prompt := contract.I18n{En: truncate(j.Pending.Prompt, 600)}
			switch j.Pending.Kind {
			case "otp":
				return jobs.Update{Status: jobs.NeedsInput, Progress: progress, Summary: otpWait, Pending: &jobs.HumanStep{Kind: contract.StepOTP, Prompt: prompt}}
			case "confirm":
				prompt.En = "Check your request, then confirm to submit it to the portal.\n" + truncate(j.Pending.Prompt, 600)
				return jobs.Update{Status: jobs.NeedsInput, Progress: progress, Summary: confirmWait, Pending: &jobs.HumanStep{Kind: contract.StepConfirm, Prompt: prompt}}
			}
		}
		return failed(portalFailure("The portal asked for a step GOVAI does not support."))
	case "done":
		if j.Result == nil || !reRequestID.MatchString(j.Result.RequestID) {
			return jobs.Update{Status: jobs.Failed, Progress: contract.I18n{En: portalFailure("The portal did not return a request ID, so GOVAI cannot tell whether the request was filed. Check the official portal before trying again.")}, Summary: "The outcome is unknown: the portal returned no request ID."}
		}
		u := jobs.Update{Status: jobs.Done, Progress: contract.I18n{En: "Request submitted"}, Summary: doneSummary}
		if surface, err := ResultSurface(j.Result.RequestID); err == nil {
			u.Surface = surface
		}
		return u
	}
	return failed(portalFailure(strings.TrimSpace(j.Message)))
}

func (f flow) Start(ctx context.Context, input json.RawMessage) (jobs.Update, error) {
	var payload map[string]string
	if err := json.Unmarshal(input, &payload); err != nil {
		return jobs.Update{}, &jobs.Error{Status: http.StatusBadRequest, Message: "Invalid job input."}
	}
	j, err := f.w.start(ctx, payload)
	if err != nil {
		return jobs.Update{}, err
	}
	u := update(j)
	u.State, _ = json.Marshal(state{WorkerID: j.ID})
	return u, nil
}

func (f flow) saved(raw []byte) (string, error) {
	var s state
	if err := json.Unmarshal(raw, &s); err != nil || !workerID.MatchString(s.WorkerID) {
		return "", &jobs.Error{Status: http.StatusConflict, Message: "This request can no longer be resumed. Start again."}
	}
	return s.WorkerID, nil
}

func (f flow) Refresh(ctx context.Context, raw []byte) (jobs.Update, error) {
	id, err := f.saved(raw)
	if err != nil {
		return jobs.Update{}, err
	}
	j, err := f.w.get(ctx, id)
	if err != nil {
		return jobs.Update{}, err
	}
	return update(j), nil
}

// Answer forwards the PIN or the confirmation. The PIN is checked for shape
// first, so a typo keeps the step open without using one of the portal's tries.
func (f flow) Answer(ctx context.Context, raw []byte, a jobs.Answer) (jobs.Update, error) {
	id, err := f.saved(raw)
	if err != nil {
		return jobs.Update{}, err
	}
	var body map[string]any
	switch a.Type {
	case "otp":
		if !rePIN.MatchString(a.Text) {
			return jobs.Update{}, &jobs.Error{Status: http.StatusBadRequest, Message: "The PIN must be 6 letters or digits."}
		}
		body = map[string]any{"type": "otp", "text": a.Text}
	case "confirm":
		body = map[string]any{"type": "confirm", "confirm": a.Confirm}
	default:
		return jobs.Update{}, &jobs.Error{Status: http.StatusBadRequest, Message: "This step needs a PIN or a confirmation."}
	}
	j, err := f.w.answer(ctx, id, body)
	if err != nil {
		return jobs.Update{}, err
	}
	return update(j), nil
}

func (flow) Image(context.Context, []byte) (jobs.Image, error) {
	return jobs.Image{}, &jobs.Error{Status: http.StatusConflict, Message: "This request has no image challenge."}
}

func (f flow) Cancel(ctx context.Context, raw []byte) error {
	id, err := f.saved(raw)
	if err != nil {
		return nil
	}
	return f.w.remove(ctx, id)
}
