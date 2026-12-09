package client

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// newClient returns a Client for the server at url.
func newClient(t *testing.T, url string) *Client {
	t.Helper()
	c, err := New(Config{ServerURL: url, Token: "mul_test", WorkspaceID: "ws-1"})
	if err != nil {
		t.Fatalf("New() error = %v, want nil", err)
	}
	return c
}

// errorBody is the body of an error answer, as the server writes it.
type errorBody struct {
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
}

// respond writes a JSON body with the given status.
func respond(t *testing.T, w http.ResponseWriter, status int, body string) {
	t.Helper()
	w.WriteHeader(status)
	if _, err := w.Write([]byte(body)); err != nil {
		t.Errorf("write response: %v", err)
	}
}

func TestNew_WithoutServerURL_ReturnsError(t *testing.T) {
	//* Given
	config := Config{Token: "mul_test", WorkspaceID: "ws-1"}

	//* When
	_, err := New(config)

	//* Then
	if err == nil {
		t.Error("New() error = nil, want an error")
	}
}

func TestNew_WithServerURLWithoutScheme_ReturnsError(t *testing.T) {
	//* Given
	config := Config{ServerURL: "api.multica.ai", Token: "mul_test", WorkspaceID: "ws-1"}

	//* When
	_, err := New(config)

	//* Then
	if err == nil {
		t.Error("New() error = nil, want an error")
	}
}

func TestNew_WithoutToken_ReturnsError(t *testing.T) {
	//* Given
	config := Config{ServerURL: "http://localhost", WorkspaceID: "ws-1"}

	//* When
	_, err := New(config)

	//* Then
	if err == nil {
		t.Error("New() error = nil, want an error")
	}
}

func TestNew_WithoutWorkspace_ReturnsError(t *testing.T) {
	//* Given
	config := Config{ServerURL: "http://localhost", Token: "mul_test"}

	//* When
	_, err := New(config)

	//* Then
	if err == nil {
		t.Error("New() error = nil, want an error")
	}
}

func TestClientDo_AnyRequest_SendsTokenAndWorkspaceHeaders(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/anything", http.StatusOK, struct{}{})
	c := newClient(t, server.URL)

	//* When
	err := c.do(t.Context(), http.MethodGet, "/api/anything", nil, nil)

	//* Then
	if err != nil {
		t.Fatalf("do() error = %v, want nil", err)
	}
	header := server.Requests()[0].Header
	authorization, workspace := header.Get("Authorization"), header.Get("X-Workspace-ID")
	if authorization != "Bearer mul_test" {
		t.Errorf("Authorization = %q, want %q", authorization, "Bearer mul_test")
	}
	if workspace != "ws-1" {
		t.Errorf("X-Workspace-ID = %q, want %q", workspace, "ws-1")
	}
}

func TestClientDo_WhenServerAnswers404_ReturnsNotFoundError(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/agents/missing", http.StatusNotFound, errorBody{Error: "agent not found"})
	c := newClient(t, server.URL)

	//* When
	err := c.do(t.Context(), http.MethodGet, "/api/agents/missing", nil, nil)

	//* Then
	if !IsNotFound(err) {
		t.Errorf("IsNotFound(%v) = false, want true", err)
	}
}

func TestClientDo_WhenServerAnswers400_ReturnsAPIErrorWithMessageAndCode(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("POST /api/agents", http.StatusBadRequest, errorBody{Error: "name is required", Code: "invalid"})
	c := newClient(t, server.URL)

	//* When
	err := c.do(t.Context(), http.MethodPost, "/api/agents", struct{}{}, nil)

	//* Then
	var apiError *APIError
	if !errors.As(err, &apiError) {
		t.Fatalf("do() error = %v, want an *APIError", err)
	}
	if apiError.Message != "name is required" {
		t.Errorf("Message = %q, want %q", apiError.Message, "name is required")
	}
	if apiError.Code != "invalid" {
		t.Errorf("Code = %q, want %q", apiError.Code, "invalid")
	}
	if IsNotFound(err) {
		t.Errorf("IsNotFound(%v) = true, want false", err)
	}
}

// A service New forgets to set is a nil-pointer panic at its first use.
func TestNew_WithValidConfig_SetsEveryService(t *testing.T) {
	//* Given
	config := Config{ServerURL: "http://127.0.0.1", Token: "mul_test", WorkspaceID: "ws-1"}

	//* When
	c, err := New(config)

	//* Then
	if err != nil {
		t.Fatalf("New() error = %v, want nil", err)
	}
	value := reflect.ValueOf(c).Elem()
	for i := range value.NumField() {
		field := value.Type().Field(i)
		if field.Type.Kind() != reflect.Pointer || !strings.HasSuffix(field.Type.Elem().Name(), "Service") {
			continue
		}
		if value.Field(i).IsNil() {
			t.Errorf("New().%s = nil, want a service", field.Name)
		}
	}
}
