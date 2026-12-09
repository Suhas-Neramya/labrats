package masking

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"google.golang.org/genai"
)

const (
	layer2Budget  = 20 * time.Second
	layer2Backoff = 300 * time.Millisecond
)

// retryModel retries a transient failure once. Both attempts share one time budget, and a second failure still fails closed.
type retryModel struct {
	inner   Model
	backoff time.Duration
}

func (r retryModel) GenerateJSON(ctx context.Context, instruction, text string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, layer2Budget)
	defer cancel()
	out, err := r.inner.GenerateJSON(ctx, instruction, text)
	if err == nil || !transient(err) {
		return out, err
	}
	select {
	case <-time.After(r.backoff):
	case <-ctx.Done():
		return "", err
	}
	return r.inner.GenerateJSON(ctx, instruction, text)
}

func transient(err error) bool {
	var apiErr genai.APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code >= http.StatusInternalServerError ||
			apiErr.Status == "UNAVAILABLE" || apiErr.Status == "DEADLINE_EXCEEDED"
	}
	return strings.Contains(err.Error(), "DEADLINE_EXCEEDED")
}
