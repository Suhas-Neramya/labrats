package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"gov-ai/backend/internal/connectors/contract"
)

type fakeFlow struct{ cancelled int }

func (f *fakeFlow) Start(context.Context, json.RawMessage) (Update, error) {
	return Update{Status: NeedsInput, Pending: &HumanStep{Kind: contract.StepOTP, Prompt: contract.I18n{En: "Enter the code"}}, Progress: contract.I18n{En: "Waiting for the code"}, State: []byte("private")}, nil
}

func (f *fakeFlow) Answer(_ context.Context, state []byte, a Answer) (Update, error) {
	if string(state) != "private" || a.Type != "otp" || a.Text != "123456" {
		return Update{}, &Error{400, "wrong code"}
	}
	return Update{Status: Done, Progress: contract.I18n{En: "Done"}, Summary: "Finished."}, nil
}

func (f *fakeFlow) Refresh(context.Context, []byte) (Update, error) { return Update{}, ErrNoRefresh }
func (f *fakeFlow) Image(context.Context, []byte) (Image, error)    { return Image{}, nil }
func (f *fakeFlow) Cancel(context.Context, []byte) error {
	f.cancelled++
	return nil
}

func manager() (*Manager, *fakeFlow, *MemoryStore, *time.Time) {
	store, flow, now := NewMemoryStore(), &fakeFlow{}, time.Now()
	m := NewManager(store)
	m.SetClock(func() time.Time { return now })
	m.Register("svc", flow)
	return m, flow, store, &now
}

func TestClaimGivesAgentJobsToOneOwner(t *testing.T) {
	m, _, _, _ := manager()
	ctx := context.Background()
	j, err := m.Start(ctx, "", "svc", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Owned(ctx, j.ID, "alice"); err == nil {
		t.Fatal("unclaimed job readable by a user")
	}
	if err := m.Claim(ctx, j.ID, "alice"); err != nil {
		t.Fatal(err)
	}
	if err := m.Claim(ctx, j.ID, "bob"); err == nil {
		t.Fatal("claimed job taken by another owner")
	}
	if err := m.Owned(ctx, j.ID, "alice"); err != nil {
		t.Fatal(err)
	}
}

func TestAnswerKeepsStepOnRefusalAndDropsStateWhenDone(t *testing.T) {
	m, _, store, _ := manager()
	ctx := context.Background()
	j, _ := m.Start(ctx, "alice", "svc", nil)
	if _, err := m.Answer(ctx, j.ID, Answer{Type: "otp", Text: "000000"}); err == nil {
		t.Fatal("wrong code accepted")
	}
	if again, _ := m.Get(ctx, j.ID); again.Status != NeedsInput || again.Pending == nil {
		t.Fatalf("refused answer closed the step: %+v", again)
	}
	done, err := m.Answer(ctx, j.ID, Answer{Type: "otp", Text: "123456"})
	if err != nil || done.Status != Done || done.Pending != nil || len(done.Progress) != 2 {
		t.Fatalf("done=%+v err=%v", done, err)
	}
	record, _ := store.GetJob(ctx, j.ID)
	if record.State != nil {
		t.Fatal("private state kept after the job finished")
	}
	if view := done.Agent(); view.Summary != "Finished." || view.Waiting != "" {
		t.Fatalf("agent view %+v", view)
	}
}

func TestUnansweredJobExpires(t *testing.T) {
	m, flow, _, now := manager()
	ctx := context.Background()
	j, _ := m.Start(ctx, "alice", "svc", nil)
	*now = now.Add(Lifetime + time.Second)
	expired, err := m.Get(ctx, j.ID)
	if err != nil || expired.Status != Expired || expired.Pending != nil || flow.cancelled != 1 {
		t.Fatalf("expired=%+v err=%v cancelled=%d", expired, err, flow.cancelled)
	}
	var jobErr *Error
	if _, err := m.Answer(ctx, j.ID, Answer{Type: "otp", Text: "123456"}); !errors.As(err, &jobErr) || jobErr.Status != 409 {
		t.Fatalf("expired job accepted an answer: %v", err)
	}
	*now = now.Add(Keep + time.Second)
	if _, err := m.Get(ctx, j.ID); !errors.As(err, &jobErr) || jobErr.Status != 404 {
		t.Fatalf("old finished job still readable: %v", err)
	}
}
