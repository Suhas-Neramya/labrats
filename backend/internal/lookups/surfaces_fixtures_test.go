package lookups

import (
	"testing"
	"time"

	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/a2ui/surfacefix"
	"gov-ai/backend/internal/connectors/contract"
	"gov-ai/backend/internal/jobs"
)

const composedLayout = `{"components":[
 {"id":"root","component":"Column","children":["card"]},
 {"id":"card","component":"Card","child":"body"},
 {"id":"body","component":"Column","children":["title","who","rule","subjects","note"],"align":"start"},
 {"id":"title","component":"Text","text":"### Your results"},
 {"id":"who","component":"Row","children":["exam","year"],"justify":"spaceBetween"},
 {"id":"exam","component":"Text","text":{"@path":"/result/exam"}},
 {"id":"year","component":"Text","text":{"@path":"/result/year"},"variant":"caption"},
 {"id":"rule","component":"Divider"},
 {"id":"subjects","component":"List","children":{"componentId":"line","path":"/result/subjects"}},
 {"id":"line","component":"Row","children":["subject","grade"],"justify":"spaceBetween"},
 {"id":"subject","component":"Text","text":{"@path":"subject"}},
 {"id":"grade","component":"Text","text":{"@path":"grade"}},
 {"id":"note","component":"Text","text":{"@path":"/result/details"},"variant":"caption"}]}`

// jobOf shows an update the way the jobs API returns it.
func jobOf(u jobs.Update) jobs.Job {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return jobs.Job{ID: "job_fixture", ServiceID: "exams", Status: u.Status, Pending: u.Pending, Progress: []contract.I18n{u.Progress}, Summary: u.Summary, Surface: u.Surface, CreatedAt: at, UpdatedAt: at, ExpiresAt: at}
}

// TestJobSurfaceFixtures keeps the lookup job states the UI card must show.
func TestJobSurfaceFixtures(t *testing.T) {
	result := &Result{Exam: "G.C.E. Advanced Level", Year: "2025", CandidateName: "Sample Candidate", Details: "Z-score 1.2", Subjects: []Subject{{Subject: "Physics", Grade: "A"}, {Subject: "Chemistry", Grade: "B"}}}
	layout, err := a2ui.ParseLayout([]byte(composedLayout))
	if err != nil {
		t.Fatal(err)
	}
	surfacefix.Check(t, "job_lookups_", map[string]any{
		"running":         jobOf(jobs.Update{Status: jobs.Running, Progress: contract.I18n{En: "Opening the official results page"}, Summary: "running"}),
		"captcha_native":  jobOf(jobs.Update{Status: jobs.NeedsInput, Pending: nativeFlow{}.pending(), Progress: captchaPrompt, Summary: waitSummary}),
		"captcha_image":   jobOf(browserFlow{}.update(Lookup{Status: "awaiting_verification", Message: "Verification needed"}, nil)),
		"result_standard": jobOf(done(result, "Results received", nil)),
		"result_composed": jobOf(done(result, "Results received", layout)),
		"failed":          jobOf(failed("The official service did not respond.")),
	})
}
