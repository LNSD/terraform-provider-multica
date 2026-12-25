package multicatest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// APIRequest is a request to a real Multica server that neither the
// provider's client nor the multica CLI makes, such as signing a person in.
type APIRequest struct {
	Method, URL string
	// Token is the bearer token, "" for none.
	Token string
	// WorkspaceID is the workspace the request acts in, "" for none.
	WorkspaceID string
	// Body is sent as JSON.
	Body any
}

// SendJSON sends r and decodes the response into out, unless out is nil. An
// answer other than 2xx is an error naming the method and URL.
func SendJSON(ctx context.Context, r APIRequest, out any) error {
	encoded, err := json.Marshal(r.Body)
	if err != nil {
		return fmt.Errorf("encoding %s %s: %w", r.Method, r.URL, err)
	}
	request, err := http.NewRequestWithContext(ctx, r.Method, r.URL, bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	if r.WorkspaceID != "" {
		request.Header.Set("X-Workspace-ID", r.WorkspaceID)
	}
	if r.Token != "" {
		request.Header.Set("Authorization", "Bearer "+r.Token)
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return fmt.Errorf("%s %s: %w", r.Method, r.URL, err)
	}
	// Closed after the status check and any decode; a close error adds nothing to that result.
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode/100 != 2 {
		return fmt.Errorf("%s %s: %s", r.Method, r.URL, response.Status)
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(out); err != nil {
		return fmt.Errorf("decoding %s %s: %w", r.Method, r.URL, err)
	}
	return nil
}
