package ebmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"gov-ai/backend/internal/jobs"
)

// worker talks to the browser worker's /jobs API for the "ebmd" site script.
// The base URL is fixed configuration, never a value from a request.
type worker struct {
	base string
	http *http.Client
}

type workerJob struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
	Pending *struct {
		Kind   string `json:"kind"`
		Prompt string `json:"prompt"`
	} `json:"pending"`
	Result *struct {
		RequestID string `json:"requestId"`
	} `json:"result"`
}

var workerID = regexp.MustCompile(`^[A-Za-z0-9_-]{40,64}$`)

func newWorker(base string, client *http.Client) *worker {
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	return &worker{base: strings.TrimRight(base, "/"), http: client}
}

func unavailable() error {
	return &jobs.Error{Status: http.StatusServiceUnavailable, Message: "The browser worker is not available. Nothing was sent to the portal; try again shortly or use the official portal."}
}

func (w *worker) do(ctx context.Context, method, path string, body any) (workerJob, error) {
	if !strings.HasPrefix(w.base, "http://127.0.0.1:") && !strings.HasPrefix(w.base, "http://localhost:") {
		return workerJob{}, unavailable()
	}
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return workerJob{}, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, w.base+path, reader)
	if err != nil {
		return workerJob{}, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := w.http.Do(req)
	if err != nil {
		return workerJob{}, unavailable()
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&e)
		// The worker's own text is safe (it never echoes input), but only relay a bad request or a busy worker.
		switch resp.StatusCode {
		case http.StatusBadRequest:
			return workerJob{}, &jobs.Error{Status: http.StatusBadRequest, Message: "The portal script did not accept the request."}
		case http.StatusTooManyRequests:
			return workerJob{}, &jobs.Error{Status: http.StatusTooManyRequests, Message: "The browser worker is busy. Try again shortly."}
		case http.StatusNotFound:
			return workerJob{}, &jobs.Error{Status: http.StatusNotFound, Message: "This request is no longer open on the portal. Start again."}
		}
		return workerJob{}, fmt.Errorf("browser worker answered %d", resp.StatusCode)
	}
	var out workerJob
	if method == http.MethodDelete {
		return out, nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil || !workerID.MatchString(out.ID) {
		return workerJob{}, fmt.Errorf("browser worker returned an invalid job")
	}
	return out, nil
}

func (w *worker) start(ctx context.Context, input map[string]string) (workerJob, error) {
	return w.do(ctx, http.MethodPost, "/jobs", map[string]any{"site": "ebmd", "input": input})
}
func (w *worker) get(ctx context.Context, id string) (workerJob, error) {
	return w.do(ctx, http.MethodGet, "/jobs/"+id, nil)
}
func (w *worker) answer(ctx context.Context, id string, body map[string]any) (workerJob, error) {
	return w.do(ctx, http.MethodPost, "/jobs/"+id+"/step", body)
}
func (w *worker) remove(ctx context.Context, id string) error {
	_, err := w.do(ctx, http.MethodDelete, "/jobs/"+id, nil)
	return err
}
