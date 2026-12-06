package client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// newTestClient returns a Client talking to an httptest server that answers
// every request with handler.
func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	c, err := New(Config{ServerURL: server.URL, Token: "mul_test", WorkspaceID: "ws-1"})
	if err != nil {
		t.Fatalf("New() error = %v, want nil", err)
	}
	return c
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
	var authorization, workspace string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Get("Authorization")
		workspace = r.Header.Get("X-Workspace-ID")
		respond(t, w, http.StatusOK, `{}`)
	})

	//* When
	err := c.do(context.Background(), http.MethodGet, "/api/anything", nil, nil)

	//* Then
	if err != nil {
		t.Fatalf("do() error = %v, want nil", err)
	}
	if authorization != "Bearer mul_test" {
		t.Errorf("Authorization = %q, want %q", authorization, "Bearer mul_test")
	}
	if workspace != "ws-1" {
		t.Errorf("X-Workspace-ID = %q, want %q", workspace, "ws-1")
	}
}

func TestClientDo_WhenServerAnswers404_ReturnsNotFoundError(t *testing.T) {
	//* Given
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		respond(t, w, http.StatusNotFound, `{"error":"agent not found"}`)
	})

	//* When
	err := c.do(context.Background(), http.MethodGet, "/api/agents/missing", nil, nil)

	//* Then
	if !IsNotFound(err) {
		t.Errorf("IsNotFound(%v) = false, want true", err)
	}
}

func TestClientDo_WhenServerAnswers400_ReturnsAPIErrorWithMessageAndCode(t *testing.T) {
	//* Given
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		respond(t, w, http.StatusBadRequest, `{"error":"name is required","code":"invalid"}`)
	})

	//* When
	err := c.do(context.Background(), http.MethodPost, "/api/agents", struct{}{}, nil)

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
