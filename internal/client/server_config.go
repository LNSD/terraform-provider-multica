package client

import (
	"context"
	"fmt"
	"net/http"
)

// GetServerVersion calls GET /api/config and returns its server_version.
//
// The result is empty when the server does not report a version, which is
// the case for a development build.
//
//upstream:handler GetConfig
func (c *Client) GetServerVersion(ctx context.Context) (string, error) {
	var response struct {
		ServerVersion string `json:"server_version"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/config", nil, &response); err != nil {
		return "", fmt.Errorf("get server version: %w", err)
	}
	return response.ServerVersion, nil
}
