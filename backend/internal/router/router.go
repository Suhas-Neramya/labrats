package router

import (
	"context"
	"errors"

	"gov-ai/backend/internal/lookups"
)

type Router struct{ exams *lookups.Client }

func New(client *lookups.Client) *Router { return &Router{exams: client} }
func (r *Router) Start(ctx context.Context, serviceID string, request lookups.Request) (lookups.Lookup, error) {
	if serviceID != "exams" {
		return lookups.Lookup{}, errors.New("service is not connected")
	}
	if r == nil || r.exams == nil {
		return lookups.Lookup{}, errors.New("examinations lookup is not configured")
	}
	return r.exams.Start(ctx, request)
}
