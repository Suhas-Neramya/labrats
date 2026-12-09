package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/connectors/contract"
)

var coreToolNames = []string{"discover_government_services", "plan_service_task", "get_service_form", "show_sensitive_value", "get_job_status", "describe_result_schema", "compose_surface"}

// CoreTools returns the GOVAIMCP core tools, which read the registry and jobs.
func (r *Registry) CoreTools() []contract.Tool {
	return []contract.Tool{
		contract.NewTool("discover_government_services", "Find Sri Lankan government services by the user's need in their own words, or by category. Returns connected services, which GOVAI tools can do, and guidance-only services (connected false), which GOVAI can only explain with their official link.", func(_ context.Context, q Query) (any, error) {
			return r.Discover(q)
		}),
		contract.NewTool("plan_service_task", "Give a truthful, non-executing plan for a service task: steps, what the user must provide, human steps and the official link. Unconnected services receive guidance only.", func(_ context.Context, in struct {
			ServiceID string `json:"serviceId"`
			Task      string `json:"task"`
			Language  string `json:"language,omitempty"`
		}) (any, error) {
			return r.Plan(in.ServiceID, in.Task, in.Language)
		}),
		contract.NewTool("get_service_form", "Return a trusted A2UI form ONLY after the user requests a candidate lookup, an explicit form, or service browsing. Do not call to answer information questions. For serviceId exams, optional exam id (al, ol, scholarship) and exact official year label are public context only. The first stage asks only for an official exam choice; after the user selects it, the next stage shows the exam's official year labels. A mismatching year is left blank with a notice. The requiredFields, missingFields and availableYears metadata describe the form. Never pass protected values. Use serviceId doenets only to browse public services/news/resources. To show a generated form for one connector tool, pass tool (for example doenets_start_exam_lookup) with exam and year as public prefill; the user's submission goes to the tool directly and does not return to you.", func(ctx context.Context, in struct {
			ServiceID string `json:"serviceId,omitempty"`
			Tool      string `json:"tool,omitempty"`
			Exam      string `json:"exam,omitempty"`
			Year      string `json:"year,omitempty"`
		}) (any, error) {
			if in.Tool != "" {
				result, err := a2ui.GetServiceForm(r, in.Tool, map[string]any{"exam": in.Exam, "year": in.Year}, "en")
				return result.Data, err
			}
			result, err := r.Form(ctx, in.ServiceID, map[string]any{"exam": in.Exam, "year": in.Year})
			return result.Data, err
		}),
		contract.NewTool("show_sensitive_value", "Show a masked value (a ⟦pii:...⟧ placeholder the user already gave) to its owner in the app, never to the model. Pass the placeholder exactly as it appears; the value is shown only to the user and is never returned here.", func(ctx context.Context, in struct {
			Handle string `json:"handle" jsonschema:"the ⟦pii:...⟧ placeholder, exactly as written"`
			Label  string `json:"label,omitempty" jsonschema:"short caption for the value, such as Your student ID"`
		}) (any, error) {
			return r.showSensitiveValue(ctx, in.Handle, in.Label)
		}),
		contract.NewTool("describe_result_schema", "Describe the SHAPE of a verified examination result: data paths, types, meanings and the layout components you may use. It contains no values. Call it before compose_surface.", func(context.Context, struct{}) (any, error) {
			return a2ui.ResultSchema(), nil
		}),
		contract.NewTool("compose_surface", "Design the layout of the examination result card the user will see after their lookup. Send a flat A2UI component tree (root: Column id \"root\") using Column, Row, Card, List, Divider and Text only. Show data only through {\"@path\": ...} bindings listed by describe_result_schema; literal text is for short labels and headings. You never see result values: the server fills the layout with the verified result when the lookup completes, and falls back to the standard layout if the tree is invalid. Call it before opening the lookup form, at most once per lookup, and only when a custom layout helps the user (for example emphasising grades or a compact summary).", func(_ context.Context, in struct {
			Components []map[string]any `json:"components" jsonschema:"flat component list"`
		}) (any, error) {
			encoded, err := json.Marshal(map[string]any{"components": in.Components})
			if err == nil {
				_, err = a2ui.ParseLayout(encoded)
			}
			if err != nil {
				return map[string]any{"accepted": false, "error": err.Error(), "note": "The standard layout will be used unless you send a corrected tree."}, nil
			}
			return map[string]any{"accepted": true, "layout": map[string]any{"components": in.Components}, "note": "Layout accepted. It will be filled with the verified result in the app; you will not see the values."}, nil
		}),
		contract.NewTool("get_job_status", "Read the status of a job a connector started: running, needs_input (the user must do a human step in the app), done, failed or expired, plus a safe summary. Never returns private results, captcha answers or codes.", func(ctx context.Context, in struct {
			ID string `json:"id"`
		}) (any, error) {
			if r.jobs == nil {
				return nil, errors.New("jobs are not configured")
			}
			return r.jobs.Status(ctx, in.ID)
		}),
	}
}

func (r *Registry) showSensitiveValue(ctx context.Context, handle, label string) (any, error) {
	if r.masker == nil {
		return nil, errors.New("showing saved sensitive values is not available")
	}
	if _, err := r.masker.Unmask(ctx, handle); err != nil {
		return nil, errors.New("that value is not available to show")
	}
	if label = strings.TrimSpace(label); label == "" || len(label) > 80 {
		label = "Your saved value"
	}
	surface, err := a2ui.SensitiveValue(handle, label)
	if err != nil {
		return nil, err
	}
	return map[string]any{"status": "The value is shown to the user in the app. You cannot see it.", "a2ui": surface}, nil
}
