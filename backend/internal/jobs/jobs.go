// Package jobs is Contract 2 of the GOVAI PoC: long portal flows run as jobs,
// and steps only a person can do (captcha, texted code, confirm, payment) are
// handed to the UI as human steps.
//
// A connector supplies a Flow per service. The Manager stores each job through
// a Store, so jobs survive restarts. A flow's private state (for example an
// index number) is stored encrypted by the Store and never leaves the backend.
// Human-step answers go straight from the HTTP request to the flow and are
// never stored, logged or shown to the agent.
package jobs

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sync"
	"time"

	"gov-ai/backend/internal/connectors/contract"
)

type Status string

const (
	Running    Status = "running"
	NeedsInput Status = "needs_input"
	Done       Status = "done"
	Failed     Status = "failed"
	Expired    Status = "expired"
)

// Finished reports whether the job can no longer change.
func (s Status) Finished() bool { return s == Done || s == Failed || s == Expired }

// Widget is a third-party challenge the UI renders itself, such as hCaptcha.
type Widget struct {
	Type    string `json:"type"`
	SiteKey string `json:"siteKey"`
}

// HumanStep is the step a job waits on.
type HumanStep struct {
	Kind      contract.HumanStepKind `json:"kind"`
	Prompt    contract.I18n          `json:"prompt"`
	ImageURL  string                 `json:"imageUrl,omitempty"` // captcha_image: served by the backend
	Widget    *Widget                `json:"widget,omitempty"`   // captcha_click with a native widget
	URL       string                 `json:"url,omitempty"`      // payment_handoff: the official payment page
	ExpiresAt time.Time              `json:"expiresAt"`
}

// Job is what the UI sees. Surface is the private result for the owner only.
type Job struct {
	ID        string            `json:"id"`
	OwnerID   string            `json:"-"`
	ServiceID string            `json:"serviceId"`
	Status    Status            `json:"status"`
	Pending   *HumanStep        `json:"pending,omitempty"`
	Progress  []contract.I18n   `json:"progress"`
	Summary   string            `json:"summary"`
	Surface   []json.RawMessage `json:"surface,omitempty"`
	CreatedAt time.Time         `json:"createdAt"`
	UpdatedAt time.Time         `json:"updatedAt"`
	ExpiresAt time.Time         `json:"expiresAt"`
}

// AgentView is all the agent may read about a job: no answers, no private results.
type AgentView struct {
	ID        string                 `json:"id"`
	ServiceID string                 `json:"serviceId"`
	Status    Status                 `json:"status"`
	Waiting   contract.HumanStepKind `json:"waitingFor,omitempty"`
	Summary   string                 `json:"summary"`
}

func (j Job) Agent() AgentView {
	v := AgentView{ID: j.ID, ServiceID: j.ServiceID, Status: j.Status, Summary: j.Summary}
	if j.Pending != nil {
		v.Waiting = j.Pending.Kind
	}
	return v
}

// Record is a job plus the flow's private state, as a Store keeps it.
type Record struct {
	Job
	State []byte
}

// Store keeps jobs. It must encrypt State and Surface at rest.
type Store interface {
	CreateJob(ctx context.Context, r Record) error
	GetJob(ctx context.Context, id string) (Record, error)
	UpdateJob(ctx context.Context, r Record) error
	DeleteJob(ctx context.Context, id string) error
	DeleteJobsBefore(ctx context.Context, t time.Time) error
}

// ErrNotFound is returned by a Store for an unknown job.
var ErrNotFound = errors.New("job not found")

// Answer is a person's answer to the pending step. It is passed to the flow and
// then dropped.
type Answer struct {
	Type       string `json:"type"` // token | click | key | text | otp | confirm
	Token      string `json:"token,omitempty"`
	X          int    `json:"x,omitempty"`
	Y          int    `json:"y,omitempty"`
	Key        string `json:"key,omitempty"`
	Text       string `json:"text,omitempty"`
	ViewportID string `json:"viewportId,omitempty"`
	Confirm    bool   `json:"confirm,omitempty"`
}

// Image is a captcha screenshot for a captcha_image step.
type Image struct {
	Image      string `json:"image"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	ViewportID string `json:"viewportId"`
}

// Update is what a flow reports after each step. State nil keeps the old state.
type Update struct {
	Status   Status
	Pending  *HumanStep
	Progress contract.I18n // appended to the job's progress log when set
	Summary  string        // safe for the agent; never private values
	Surface  []json.RawMessage
	State    []byte
}

// Flow runs one service's portal flow. Methods get the job's private state.
type Flow interface {
	Start(ctx context.Context, input json.RawMessage) (Update, error)
	Answer(ctx context.Context, state []byte, answer Answer) (Update, error)
	// Refresh polls a flow that runs elsewhere, such as the browser worker.
	Refresh(ctx context.Context, state []byte) (Update, error)
	Image(ctx context.Context, state []byte) (Image, error)
	Cancel(ctx context.Context, state []byte) error
}

// Error carries an HTTP status for the jobs API.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string   { return e.Message }
func (e *Error) HTTPStatus() int { return e.Status }

// Lifetime is how long an unfinished job and its human step stay open.
const Lifetime = 10 * time.Minute

// Keep is how long finished jobs stay readable before they are deleted.
const Keep = 24 * time.Hour

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

// ValidID reports whether id has the shape of a job ID.
func ValidID(id string) bool { return idPattern.MatchString(id) }

// Manager runs jobs. Its methods are safe for concurrent use.
type Manager struct {
	store Store
	flows map[string]Flow
	now   func() time.Time
	locks sync.Map // job ID -> *sync.Mutex
}

func NewManager(store Store) *Manager {
	return &Manager{store: store, flows: map[string]Flow{}, now: time.Now}
}

// Register sets the flow for a service. Call it before serving requests.
func (m *Manager) Register(serviceID string, f Flow) { m.flows[serviceID] = f }

// SetClock replaces the clock, for tests.
func (m *Manager) SetClock(now func() time.Time) { m.now = now }

func (m *Manager) lock(id string) func() {
	mu, _ := m.locks.LoadOrStore(id, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	return mu.(*sync.Mutex).Unlock
}

func newID() (string, error) {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", errors.New("could not create job")
	}
	return base64.RawURLEncoding.EncodeToString(random[:]), nil
}

func (m *Manager) apply(r *Record, u Update) {
	now := m.now()
	r.Status = u.Status
	r.Pending = u.Pending
	if r.Pending != nil {
		if r.Pending.ExpiresAt.IsZero() {
			r.Pending.ExpiresAt = r.ExpiresAt
		}
		if r.Pending.Kind == contract.StepCaptchaImage {
			r.Pending.ImageURL = "/api/jobs/" + r.ID + "/step/image"
		}
	}
	if u.Progress.En != "" && (len(r.Progress) == 0 || r.Progress[len(r.Progress)-1] != u.Progress) {
		r.Progress = append(r.Progress, u.Progress)
	}
	if u.Summary != "" {
		r.Summary = u.Summary
	}
	if u.Surface != nil {
		r.Surface = u.Surface
	}
	if u.State != nil {
		r.State = u.State
	}
	if r.Status.Finished() {
		// The flow's private inputs are not needed once the job is over.
		r.State = nil
		r.Pending = nil
		r.ExpiresAt = now.Add(Keep)
	}
	r.UpdatedAt = now
}

// Start begins a job for a service. ownerID may be empty for a job the agent
// starts; the chat route then claims it for the user.
func (m *Manager) Start(ctx context.Context, ownerID, serviceID string, input any) (Job, error) {
	f, ok := m.flows[serviceID]
	if !ok {
		return Job{}, &Error{http.StatusNotFound, "This service cannot run jobs."}
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return Job{}, &Error{http.StatusBadRequest, "Invalid job input."}
	}
	_ = m.store.DeleteJobsBefore(ctx, m.now())
	id, err := newID()
	if err != nil {
		return Job{}, err
	}
	u, err := f.Start(ctx, raw)
	if err != nil {
		return Job{}, err
	}
	now := m.now()
	r := Record{Job: Job{ID: id, OwnerID: ownerID, ServiceID: serviceID, Progress: []contract.I18n{}, CreatedAt: now, ExpiresAt: now.Add(Lifetime)}}
	m.apply(&r, u)
	if err := m.store.CreateJob(ctx, r); err != nil {
		if u.State != nil {
			_ = f.Cancel(ctx, u.State)
		}
		return Job{}, fmt.Errorf("could not save job: %w", err)
	}
	return r.Job, nil
}

// load reads a job and expires it when its time is up.
func (m *Manager) load(ctx context.Context, id string) (Record, error) {
	if !ValidID(id) {
		return Record{}, &Error{http.StatusBadRequest, "Invalid job id."}
	}
	r, err := m.store.GetJob(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return Record{}, &Error{http.StatusNotFound, "This job expired or was closed. Start again."}
	}
	if err != nil {
		return Record{}, err
	}
	if !m.now().Before(r.ExpiresAt) {
		if r.Status.Finished() {
			_ = m.store.DeleteJob(ctx, id)
			return Record{}, &Error{http.StatusNotFound, "This job expired or was closed. Start again."}
		}
		if f := m.flows[r.ServiceID]; f != nil && r.State != nil {
			_ = f.Cancel(ctx, r.State)
		}
		m.apply(&r, Update{Status: Expired, Progress: contract.I18n{En: "The time to finish this step ran out. Start again."}, Summary: "The job expired before it finished."})
		if err := m.store.UpdateJob(ctx, r); err != nil {
			return Record{}, err
		}
	}
	return r, nil
}

// Get returns a job, polling its flow first when the flow runs elsewhere.
func (m *Manager) Get(ctx context.Context, id string) (Job, error) {
	unlock := m.lock(id)
	defer unlock()
	r, err := m.load(ctx, id)
	if err != nil || r.Status.Finished() || r.State == nil {
		return r.Job, err
	}
	f := m.flows[r.ServiceID]
	if f == nil {
		return r.Job, nil
	}
	u, err := f.Refresh(ctx, r.State)
	if errors.Is(err, ErrNoRefresh) {
		return r.Job, nil
	}
	if err != nil {
		return Job{}, err
	}
	m.apply(&r, u)
	if err := m.store.UpdateJob(ctx, r); err != nil {
		return Job{}, err
	}
	return r.Job, nil
}

// ErrNoRefresh is returned by Flow.Refresh when the job only changes on answers.
var ErrNoRefresh = errors.New("flow has nothing to poll")

// Answer forwards a person's answer to the pending step. The answer is not
// stored. While the flow works the job shows as running, so a second answer
// is refused.
func (m *Manager) Answer(ctx context.Context, id string, a Answer) (Job, error) {
	unlock := m.lock(id)
	r, err := m.load(ctx, id)
	if err != nil {
		unlock()
		return Job{}, err
	}
	f := m.flows[r.ServiceID]
	if r.Status != NeedsInput || r.Pending == nil || f == nil {
		unlock()
		return Job{}, &Error{http.StatusConflict, "This job is not waiting for an answer."}
	}
	pending, state := r.Pending, r.State
	r.Status, r.Pending = Running, nil
	if err := m.store.UpdateJob(ctx, r); err != nil {
		unlock()
		return Job{}, err
	}
	unlock()

	u, flowErr := f.Answer(ctx, state, a)

	unlock = m.lock(id)
	defer unlock()
	current, err := m.load(ctx, id)
	if err != nil {
		// Closed or expired while the flow ran: never bring it back.
		return Job{}, err
	}
	if flowErr != nil {
		// The answer was refused before reaching the portal; the step stays open.
		current.Status, current.Pending = NeedsInput, pending
		if err := m.store.UpdateJob(ctx, current); err != nil {
			return Job{}, err
		}
		return Job{}, flowErr
	}
	m.apply(&current, u)
	if err := m.store.UpdateJob(ctx, current); err != nil {
		return Job{}, err
	}
	return current.Job, nil
}

// Image returns the captcha screenshot of a captcha_image step.
func (m *Manager) Image(ctx context.Context, id string) (Image, error) {
	unlock := m.lock(id)
	defer unlock()
	r, err := m.load(ctx, id)
	if err != nil {
		return Image{}, err
	}
	if r.Status != NeedsInput || r.Pending == nil || r.Pending.Kind != contract.StepCaptchaImage {
		return Image{}, &Error{http.StatusConflict, "This job has no image challenge."}
	}
	return m.flows[r.ServiceID].Image(ctx, r.State)
}

// Cancel closes a job and releases its flow.
func (m *Manager) Cancel(ctx context.Context, id string) error {
	unlock := m.lock(id)
	defer unlock()
	r, err := m.load(ctx, id)
	if err != nil {
		return err
	}
	if f := m.flows[r.ServiceID]; f != nil && r.State != nil {
		_ = f.Cancel(ctx, r.State)
	}
	return m.store.DeleteJob(ctx, id)
}

// Owned returns a job only to its owner.
func (m *Manager) Owned(ctx context.Context, id, ownerID string) error {
	r, err := m.load(ctx, id)
	if err != nil {
		return err
	}
	if ownerID == "" || r.OwnerID != ownerID {
		return &Error{http.StatusNotFound, "This job expired or was closed. Start again."}
	}
	return nil
}

// Claim gives an unowned job (one the agent started) to a user.
func (m *Manager) Claim(ctx context.Context, id, ownerID string) error {
	unlock := m.lock(id)
	defer unlock()
	r, err := m.load(ctx, id)
	if err != nil {
		return err
	}
	if r.OwnerID == ownerID {
		return nil
	}
	if r.OwnerID != "" || ownerID == "" {
		return &Error{http.StatusNotFound, "This job expired or was closed. Start again."}
	}
	r.OwnerID = ownerID
	return m.store.UpdateJob(ctx, r)
}

// Status is the agent-facing read: status and safe summary only.
func (m *Manager) Status(ctx context.Context, id string) (AgentView, error) {
	j, err := m.Get(ctx, id)
	if err != nil {
		return AgentView{}, err
	}
	return j.Agent(), nil
}
