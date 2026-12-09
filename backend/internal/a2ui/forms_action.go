package a2ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"

	"gov-ai/backend/internal/connectors/contract"
)

const maxFormBody = 32 << 10

// FormAction serves POST /api/forms/{tool}/submit. A submitted form calls the
// tool handler directly, with no model round-trip. The response carries the
// private result surface for the UI and a short note for the chat; the note
// holds the tool's own summary, never the submitted values.
//
// Same-origin checks belong to the route wiring in main.go. protected turns
// the handles of protected fields back into values for their owner just before
// the tool runs; nil means the form has no protected support.
func FormAction(tools ToolLookup) http.Handler { return FormActionWith(tools, nil) }

// FormActionWith is FormAction with protected-field support.
func FormActionWith(tools ToolLookup, protected *Protected) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tool, ok := tools.Tool(r.PathValue("tool"))
		if !ok || tool.Handler == nil {
			writeFormJSON(w, http.StatusNotFound, map[string]string{"error": "This service form is not available."})
			return
		}
		var body struct {
			Values map[string]any `json:"values"`
		}
		decoder := json.NewDecoder(io.LimitReader(r.Body, maxFormBody+1))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil || decoder.More() {
			writeFormJSON(w, http.StatusBadRequest, map[string]string{"error": "The form could not be read."})
			return
		}
		values, handles, ok := protected.resolveProtected(r, tool, body.Values)
		if !ok {
			// 410 tells the browser to clear its protected fields so the user enters them again.
			writeFormJSON(w, http.StatusGone, map[string]string{"error": "A protected value is no longer available. Enter it again."})
			return
		}
		input, err := FormInput(tool, values)
		if err != nil {
			writeFormJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
			return
		}
		result, err := runTool(fromForm(r.Context()), tool, input)
		var public *UserError
		if errors.As(err, &public) {
			writeFormJSON(w, public.Status, map[string]string{"error": public.Message})
			return
		}
		if err != nil {
			// The handler's error text may echo what the user typed, so only the tool name is logged.
			log.Printf("form submit failed: tool=%s", tool.Name)
			writeFormJSON(w, http.StatusBadGateway, map[string]string{"error": "The service could not complete this request. Please try again."})
			return
		}
		outcome := OutcomeOf(result.Data)
		response := map[string]any{"note": FormNote(tool.Name, outcome.Summary)}
		if outcome.LookupID != "" {
			response["lookupId"] = outcome.LookupID
		}
		if len(outcome.A2UI) > 0 {
			if err := Validate(outcome.A2UI); err != nil {
				log.Printf("form result surface rejected: tool=%s", tool.Name)
				writeFormJSON(w, http.StatusBadGateway, map[string]string{"error": "The result could not be displayed safely."})
				return
			}
			response["a2ui"] = outcome.A2UI
		}
		if len(handles) > 0 {
			protected.Store.Consume(r.Context(), handles...)
		}
		writeFormJSON(w, http.StatusOK, response)
	})
}

// UserError is a tool failure whose message is written for the user and safe to
// show. Every other handler error is replaced by a generic one.
type UserError struct {
	Status  int
	Message string
}

func (e *UserError) Error() string { return e.Message }

// FormNote is the short masked line added to the chat after a submit.
func FormNote(toolName, summary string) string {
	note := "The user submitted the " + toolName + " form."
	if summary != "" {
		note += " " + truncate(summary, 300)
	}
	return note
}

func runTool(ctx context.Context, tool contract.Tool, input map[string]any) (result contract.Result, err error) {
	defer func() {
		if recover() != nil {
			log.Printf("form tool handler panicked: tool=%s", tool.Name)
			err = errors.New("tool handler panicked")
		}
	}()
	return tool.Handler(ctx, input)
}

// FormInput checks submitted values against the tool's schema and returns the
// handler input. Pickers and text fields arrive as strings; empty optional
// fields are dropped and integers are converted before validation, so the
// server enforces required, enum, pattern and length itself and never relies on
// the browser having run the checks.
func FormInput(tool contract.Tool, values map[string]any) (map[string]any, error) {
	fields, err := formFields(tool.InputSchema)
	if err != nil {
		return nil, errors.New("This service form is not available.")
	}
	known := map[string]field{}
	for _, f := range fields {
		known[f.name] = f
	}
	input := map[string]any{}
	for name, value := range values {
		f, ok := known[name]
		text, isText := value.(string)
		if !ok || !isText || len(text) > 1000 {
			return nil, errors.New("The form contains a field this service does not accept.")
		}
		if text == "" {
			continue
		}
		if f.schema.Type == "integer" {
			number, err := strconv.ParseInt(text, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("%s must be a whole number.", fieldLabel(f))
			}
			input[name] = number
			continue
		}
		input[name] = text
	}
	resolved, err := tool.InputSchema.Resolve(nil)
	if err != nil {
		return nil, errors.New("This service form is not available.")
	}
	if err := resolved.Validate(input); err != nil {
		return nil, errors.New("Check the form: a required value is missing or one value is not valid.")
	}
	return input, nil
}

func fieldLabel(f field) string {
	if f.schema.Title != "" {
		return f.schema.Title
	}
	return humanize(f.name)
}

func writeFormJSON(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Print("response write failed")
	}
}

// FormStepAction serves POST /api/forms/{tool}/steps/{step}: the surface of one
// later step of a multi-step form. The browser keeps the values between steps
// and the answers it already gave never travel here.
func FormStepAction(tools ToolLookup) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tool, ok := tools.Tool(r.PathValue("tool"))
		n, err := strconv.Atoi(r.PathValue("step"))
		if !ok || err != nil || n < 0 {
			writeFormJSON(w, http.StatusNotFound, map[string]string{"error": "This service form is not available."})
			return
		}
		steps, err := FormFromTool(tool, nil, "")
		if err != nil || n >= len(steps) {
			writeFormJSON(w, http.StatusNotFound, map[string]string{"error": "This service form is not available."})
			return
		}
		writeFormJSON(w, http.StatusOK, map[string]any{"a2ui": steps[n].Surface})
	})
}
