package a2ui

import (
	"encoding/json"
	"errors"
	"gov-ai/backend/internal/connectors/contract"
	"io"
	"net/http"
	"strings"
)

// Protected wires protected form fields (Contract 4): the value is posted
// straight to the backend, stored by Store, and only the returned handle goes
// into the form's data model. FormAction resolves the handle back into the
// value just before the tool handler runs, and only for the owner, tool and
// field it was stored for.
type Protected struct {
	Store ProtectedStore
	// Owner returns the session owner of a request, or "" when there is none.
	Owner func(*http.Request) string
}

const maxProtectedBody = 8 << 10

// TextFieldProtected is the Basic catalog TextField variant GOVAI uses for a
// protected field. The catalog itself only knows it as a masked input; the
// policy layers (validate.go here, form.ts in the frontend) give it its meaning:
// the binding holds a handle, never the typed value, and the user's value is
// posted straight to the backend. Build one with ProtectedField.
const TextFieldProtected = "obscured"

// SensitiveIDPrefix starts the component id of a sensitive protected field
// (a NIC, phone number). The Basic catalog has no property to say "protected
// but readable", so the id carries it: a client renders such a field as a visible
// text box with a secure-field lock. Secret fields (passwords) keep the "f" prefix
// and stay masked, and a client that ignores the prefix masks both.
const SensitiveIDPrefix = "sf"

// ProtectedField is a masked input bound at path to a handle ("" until the
// value is stored). Checks apply to the handle, so only Required makes sense;
// the server validates the real value when it is posted.
func ProtectedField(id, label, path string, checks ...Check) Component {
	return withChecks(Component{"id": id, "component": "TextField", "label": label, "variant": TextFieldProtected, "value": Path(path)}, checks)
}

// protection returns "secret", "sensitive" or "" for a field.
func (f field) protection() string {
	value, _ := f.schema.Extra[ProtectedKeyword].(string)
	return value
}

// ProtectedPost serves POST /api/protected/{tool}/{field}. It stores one
// protected value and answers with its handle. The value is never logged or
// echoed. Same-origin checks belong to the route wiring in main.go.
func ProtectedPost(tools ToolLookup, p *Protected) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		owner := ""
		if p != nil && p.Owner != nil {
			owner = p.Owner(r)
		}
		if owner == "" {
			writeFormJSON(w, http.StatusUnauthorized, map[string]string{"error": "A session is required."})
			return
		}
		tool, ok := tools.Tool(r.PathValue("tool"))
		var target *field
		if ok {
			if fields, err := formFields(tool.InputSchema); err == nil {
				for i := range fields {
					if fields[i].name == r.PathValue("field") && fields[i].protection() != "" {
						target = &fields[i]
					}
				}
			}
		}
		if target == nil {
			writeFormJSON(w, http.StatusNotFound, map[string]string{"error": "This protected field is not available."})
			return
		}
		var body struct {
			Value string `json:"value"`
		}
		decoder := json.NewDecoder(io.LimitReader(r.Body, maxProtectedBody+1))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil || decoder.More() || body.Value == "" || len(body.Value) > 1000 {
			writeFormJSON(w, http.StatusBadRequest, map[string]string{"error": "The value could not be read."})
			return
		}
		if resolved, err := target.schema.Resolve(nil); err != nil || resolved.Validate(body.Value) != nil {
			writeFormJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "Enter a valid " + strings.ToLower(fieldLabel(*target)) + "."})
			return
		}
		var handle string
		var err error
		binding := Binding{OwnerID: owner, Tool: tool.Name, Field: target.name}
		if target.protection() == "secret" {
			handle, err = p.Store.StoreSecret(r.Context(), binding, body.Value)
		} else {
			handle, err = p.Store.StoreSensitive(r.Context(), binding, body.Value)
		}
		if errors.Is(err, ErrUnrecognised) {
			writeFormJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "Enter a valid " + strings.ToLower(fieldLabel(*target)) + "."})
			return
		}
		if err != nil {
			writeFormJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "The value could not be stored safely. Try again."})
			return
		}
		writeFormJSON(w, http.StatusOK, map[string]string{"handle": handle})
	})
}

// resolveProtected swaps the handles of a submitted form's protected fields
// for the stored values. It also returns the handles it used, for consume after
// the tool accepts the form. A handle that is unknown, expired or bound to
// another owner, tool or field fails the whole submit. The values then go
// through the normal schema checks; a protected field never accepts a typed-in
// value here.
func (p *Protected) resolveProtected(r *http.Request, tool contract.Tool, values map[string]any) (resolved map[string]any, used []string, ok bool) {
	fields, err := formFields(tool.InputSchema)
	if err != nil {
		return nil, nil, false
	}
	resolved = make(map[string]any, len(values))
	for name, value := range values {
		resolved[name] = value
	}
	for _, f := range fields {
		if f.protection() == "" {
			continue
		}
		handle, present := resolved[f.name].(string)
		if !present || handle == "" {
			continue
		}
		if p == nil || p.Store == nil || p.Owner == nil {
			return nil, nil, false
		}
		text, err := p.Store.Resolve(r.Context(), Binding{OwnerID: p.Owner(r), Tool: tool.Name, Field: f.name}, handle)
		if err != nil {
			return nil, nil, false
		}
		resolved[f.name] = text
		used = append(used, handle)
	}
	return resolved, used, true
}
