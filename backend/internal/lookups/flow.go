package lookups

import (
	"bytes"
	"context"
	"encoding/json"

	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/connectors/contract"
	"gov-ai/backend/internal/jobs"
)

// Flow returns the job flow for this client: the native hCaptcha flow, or the
// browser worker flow when the client has a worker URL.
func (c *Client) Flow() jobs.Flow {
	if c.native != nil {
		return nativeFlow{c}
	}
	return browserFlow{c}
}

// ParseInput validates a lookup start request from the jobs API.
func ParseInput(raw json.RawMessage) (any, error) {
	var in Request
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&in); err != nil {
		return nil, &Error{400, "exam, year or index number is invalid"}
	}
	return in, nil
}

func decodeRequest(raw []byte) (Request, error) {
	var in Request
	if err := json.Unmarshal(raw, &in); err != nil {
		return Request{}, &Error{400, "exam, year or index number is invalid"}
	}
	return in, nil
}

var (
	captchaPrompt = contract.I18n{En: "Complete verification below to retrieve your results."}
	waitSummary   = "Waiting for the user to complete human verification in the app."
	doneSummary   = "Results received. They are shown only to the user in the app, not to you."
)

func done(result *Result, message string, layout *a2ui.Layout) jobs.Update {
	u := jobs.Update{Status: jobs.Done, Progress: contract.I18n{En: message}, Summary: doneSummary, Surface: resultSurface(result, layout)}
	if u.Surface == nil {
		u.Progress = contract.I18n{En: "Results were received but are too large to show here. Check them on the official results site."}
	}
	return u
}

func failed(message string) jobs.Update {
	return jobs.Update{Status: jobs.Failed, Progress: contract.I18n{En: message}, Summary: "The lookup ended without results: " + message}
}

type nativeFlow struct{ c *Client }

// nativeState is the job's private state: the request and the layout the agent composed for the result card.
type nativeState struct {
	Request
	Layout *a2ui.Layout `json:"layout,omitempty"`
}

func (f nativeFlow) pending() *jobs.HumanStep {
	return &jobs.HumanStep{Kind: contract.StepCaptchaClick, Prompt: captchaPrompt, Widget: &jobs.Widget{Type: "hcaptcha", SiteKey: captchaSiteKey}}
}

func (f nativeFlow) Start(ctx context.Context, input json.RawMessage) (jobs.Update, error) {
	in, err := decodeRequest(input)
	if err != nil {
		return jobs.Update{}, err
	}
	if in, err = f.c.validate(ctx, in); err != nil {
		return jobs.Update{}, err
	}
	state, err := json.Marshal(nativeState{Request: in, Layout: f.c.takeLayout(ctx)})
	if err != nil {
		return jobs.Update{}, err
	}
	return jobs.Update{Status: jobs.NeedsInput, Pending: f.pending(), Progress: captchaPrompt, Summary: waitSummary, State: state}, nil
}

// Answer submits the human-completed hCaptcha token. The token goes to the
// official API once and is dropped.
func (f nativeFlow) Answer(ctx context.Context, state []byte, a jobs.Answer) (jobs.Update, error) {
	if a.Type != "token" || len(a.Token) < 20 || len(a.Token) > 24000 {
		return jobs.Update{}, &Error{400, "Invalid verification token. Complete a fresh challenge."}
	}
	var saved nativeState
	if err := json.Unmarshal(state, &saved); err != nil {
		return jobs.Update{}, &Error{409, "This lookup can no longer be resumed. Start a new lookup."}
	}
	in := saved.Request
	result, message, retry := f.c.native.fetch(ctx, f.c.httpClient(), in, a.Token)
	switch {
	case result != nil:
		return done(result, message, saved.Layout), nil
	case retry:
		return jobs.Update{Status: jobs.NeedsInput, Pending: f.pending(), Progress: contract.I18n{En: message}, Summary: "The official service asked for verification again. " + waitSummary}, nil
	default:
		return failed(message), nil
	}
}

func (nativeFlow) Refresh(context.Context, []byte) (jobs.Update, error) {
	return jobs.Update{}, jobs.ErrNoRefresh
}

func (nativeFlow) Image(context.Context, []byte) (jobs.Image, error) {
	return jobs.Image{}, &Error{409, "This lookup uses a native CAPTCHA in chat."}
}

func (nativeFlow) Cancel(context.Context, []byte) error { return nil }

// browserFlow drives the Playwright worker; the job keeps the worker's lookup ID.
type browserFlow struct{ c *Client }

type browserState struct {
	WorkerID string       `json:"workerId"`
	Layout   *a2ui.Layout `json:"layout,omitempty"`
}

func (f browserFlow) saved(state []byte) (browserState, error) {
	var s browserState
	if err := json.Unmarshal(state, &s); err != nil || !idPattern.MatchString(s.WorkerID) {
		return browserState{}, &Error{409, "This lookup can no longer be resumed. Start a new lookup."}
	}
	return s, nil
}

func (f browserFlow) update(l Lookup, layout *a2ui.Layout) jobs.Update {
	switch l.Status {
	case "complete":
		if l.Result == nil {
			return failed("The official page did not return results.")
		}
		return done(l.Result, l.Message, layout)
	case "failed":
		return failed(l.Message)
	case "awaiting_verification":
		return jobs.Update{Status: jobs.NeedsInput, Pending: &jobs.HumanStep{Kind: contract.StepCaptchaImage, Prompt: captchaPrompt}, Progress: contract.I18n{En: l.Message}, Summary: waitSummary}
	default:
		return jobs.Update{Status: jobs.Running, Progress: contract.I18n{En: l.Message}, Summary: "The lookup is running on the official site."}
	}
}

func (f browserFlow) Start(ctx context.Context, input json.RawMessage) (jobs.Update, error) {
	in, err := decodeRequest(input)
	if err != nil {
		return jobs.Update{}, err
	}
	if in, err = f.c.validate(ctx, in); err != nil {
		return jobs.Update{}, err
	}
	l, err := f.c.workerStart(ctx, in)
	if err != nil {
		return jobs.Update{}, err
	}
	layout := f.c.takeLayout(ctx)
	u := f.update(l, layout)
	u.State, _ = json.Marshal(browserState{WorkerID: l.ID, Layout: layout})
	return u, nil
}

// Answer forwards a click, key or text to the worker's clipped challenge.
func (f browserFlow) Answer(ctx context.Context, state []byte, a jobs.Answer) (jobs.Update, error) {
	saved, err := f.saved(state)
	if err != nil {
		return jobs.Update{}, err
	}
	l, err := f.c.workerInput(ctx, saved.WorkerID, Input{Type: a.Type, X: a.X, Y: a.Y, Key: a.Key, Text: a.Text, ViewportID: a.ViewportID})
	if err != nil {
		return jobs.Update{}, err
	}
	return f.update(l, saved.Layout), nil
}

func (f browserFlow) Refresh(ctx context.Context, state []byte) (jobs.Update, error) {
	saved, err := f.saved(state)
	if err != nil {
		return jobs.Update{}, err
	}
	l, err := f.c.workerGet(ctx, saved.WorkerID)
	if err != nil {
		return jobs.Update{}, err
	}
	return f.update(l, saved.Layout), nil
}

func (f browserFlow) Image(ctx context.Context, state []byte) (jobs.Image, error) {
	saved, err := f.saved(state)
	if err != nil {
		return jobs.Image{}, err
	}
	v, err := f.c.workerVerification(ctx, saved.WorkerID)
	return jobs.Image{Image: v.Image, Width: v.Width, Height: v.Height, ViewportID: v.ViewportID}, err
}

func (f browserFlow) Cancel(ctx context.Context, state []byte) error {
	saved, err := f.saved(state)
	if err != nil {
		return nil
	}
	return f.c.workerDelete(ctx, saved.WorkerID)
}
