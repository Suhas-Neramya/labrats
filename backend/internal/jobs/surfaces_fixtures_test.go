package jobs

import (
	"testing"
	"time"

	"gov-ai/backend/internal/a2ui/surfacefix"
	"gov-ai/backend/internal/connectors/contract"
)

// TestHumanStepFixtures keeps a job for every human step kind the contract
// names, even those no connector emits yet: the card must show each one.
func TestHumanStepFixtures(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	steps := map[contract.HumanStepKind]HumanStep{
		contract.StepCaptchaImage:   {ImageURL: "/api/jobs/job_fixture/step/image"},
		contract.StepCaptchaClick:   {Widget: &Widget{Type: "hcaptcha", SiteKey: "00000000-0000-0000-0000-000000000000"}},
		contract.StepOTP:            {},
		contract.StepConfirm:        {},
		contract.StepPaymentHandoff: {URL: "https://www.rgd.gov.lk/"},
		contract.StepUpload:         {},
	}
	want := map[string]any{}
	for kind, step := range steps {
		step.Kind, step.Prompt, step.ExpiresAt = kind, contract.I18n{En: "Sample prompt for " + string(kind)}, at
		want[string(kind)] = Job{ID: "job_fixture", ServiceID: "sample", Status: NeedsInput, Pending: &step, Progress: []contract.I18n{{En: "Waiting for you"}}, Summary: "waiting", CreatedAt: at, UpdatedAt: at, ExpiresAt: at}
	}
	surfacefix.Check(t, "job_step_", want)
}
