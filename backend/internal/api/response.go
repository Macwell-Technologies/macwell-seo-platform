package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-playground/validator/v10"
)

var requestValidator = validator.New(validator.WithRequiredStructEnabled())

// ErrorDetail represents a field-level validation error.
type ErrorDetail struct {
	Field string `json:"field"`
	Rule  string `json:"rule"`
}

// ErrorEnvelope is the uniform API error payload.
type ErrorEnvelope struct {
	Error struct {
		Code      string        `json:"code"`
		Message   string        `json:"message"`
		Details   []ErrorDetail `json:"details,omitempty"`
		RequestID string        `json:"request_id,omitempty"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, r *http.Request, status int, code, message string, details ...ErrorDetail) {
	var env ErrorEnvelope
	env.Error.Code = code
	env.Error.Message = message
	env.Error.Details = details
	env.Error.RequestID = middleware.GetReqID(r.Context())
	writeJSON(w, status, env)
}

func decodeAndValidate(r *http.Request, dst any) ([]ErrorDetail, error) {
	if r.Body == nil {
		return nil, errors.New("request body is required")
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return nil, fmt.Errorf("invalid JSON payload")
	}
	// Ensure no trailing JSON objects exist after the first payload.
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing JSON content")
	}

	if err := requestValidator.Struct(dst); err != nil {
		var valErrs validator.ValidationErrors
		if errors.As(err, &valErrs) {
			details := make([]ErrorDetail, 0, len(valErrs))
			for _, fe := range valErrs {
				details = append(details, ErrorDetail{
					Field: strings.ToLower(fe.Field()),
					Rule:  fe.Tag(),
				})
			}
			return details, errors.New("validation failed")
		}
		return nil, errors.New("validation failed")
	}
	return nil, nil
}
