package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// APIError is a non-2xx response from the Multica server.
//
// The server writes errors as {"error": "...", "code": "..."}, where code is
// optional.
//
// Exported so a caller can read the status, code and message with errors.As;
// the resources use IsNotFound for now.
//
//upstream:func writeError
//upstream:func writeErrorCode
type APIError struct {
	Method     string
	Path       string
	StatusCode int
	// Message is the server's "error" field, or the raw body when the body
	// is not the usual JSON shape.
	Message string
	// Code is the server's optional machine-readable "code" field.
	Code string
	// Workflows names every workflow that blocked the request, which the
	// "issue_status_in_workflow" conflict sends while Message names only one.
	Workflows []string
}

// Error describes the failed request and the server's message.
func (e *APIError) Error() string {
	text := fmt.Sprintf("%s %s: HTTP %d", e.Method, e.Path, e.StatusCode)
	if e.Message != "" {
		text += ": " + e.Message
	}
	if len(e.Workflows) > 0 {
		text += " (workflows using it: " + strings.Join(e.Workflows, ", ") + ")"
	}
	return text
}

func newAPIError(method, path string, statusCode int, body []byte) *APIError {
	apiError := &APIError{Method: method, Path: path, StatusCode: statusCode}

	var payload struct {
		Error     string   `json:"error"`
		Code      string   `json:"code"`
		Workflows []string `json:"workflows"`
	}
	if err := json.Unmarshal(body, &payload); err == nil && payload.Error != "" {
		apiError.Message = payload.Error
		apiError.Code = payload.Code
		apiError.Workflows = payload.Workflows
	} else {
		apiError.Message = strings.TrimSpace(string(body))
	}
	return apiError
}

// notFoundInList is the 404 for an object missing from a list read at path.
// The server sent no 404: the client builds this error itself, for getters
// that list and filter because the server has no endpoint that reads one
// object, so that IsNotFound answers "not there" for them as for any other.
func notFoundInList(path, message string) error {
	return &APIError{Method: http.MethodGet, Path: path, StatusCode: http.StatusNotFound, Message: message}
}

// IsNotFound reports whether err is a 404 from the server. Resources use it
// to detect drift: an object deleted outside Terraform is removed from state.
func IsNotFound(err error) bool {
	var apiError *APIError
	if errors.As(err, &apiError) {
		return apiError.StatusCode == http.StatusNotFound
	}
	return false
}
