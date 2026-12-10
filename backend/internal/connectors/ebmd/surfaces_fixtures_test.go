package ebmd

import (
	"encoding/json"
	"testing"
	"time"

	"gov-ai/backend/internal/a2ui/surfacefix"
	"gov-ai/backend/internal/connectors/contract"
	"gov-ai/backend/internal/jobs"
)

func jobOf(u jobs.Update) jobs.Job {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return jobs.Job{ID: "job_fixture", ServiceID: ServiceID, Status: u.Status, Pending: u.Pending, Progress: []contract.I18n{u.Progress}, Summary: u.Summary, Surface: u.Surface, CreatedAt: at, UpdatedAt: at, ExpiresAt: at}
}

// TestJobSurfaceFixtures keeps each state the eBMD job can reach, as the jobs API returns it.
func TestJobSurfaceFixtures(t *testing.T) {
	states := map[string]string{
		"running": `{"status":"running","message":"Sending the PIN"}`,
		"otp":     `{"status":"needs_input","message":"A PIN was sent","pending":{"kind":"otp","prompt":"Enter the 6 character PIN sent to your phone."}}`,
		"confirm": `{"status":"needs_input","message":"Ready to submit","pending":{"kind":"confirm","prompt":"Certificate: birth. District: Colombo."}}`,
		"done":    `{"status":"done","message":"Done","result":{"requestId":"BC-2026-0001"}}`,
		"failed":  `{"status":"failed","message":"The portal refused the request. Nothing was submitted."}`,
	}
	want := map[string]any{}
	for name, body := range states {
		var state workerJob
		if err := json.Unmarshal([]byte(body), &state); err != nil {
			t.Fatal(err)
		}
		want[name] = jobOf(update(state))
	}
	surfacefix.Check(t, "job_ebmd_", want)
}
