package client

import (
	"context"
	"fmt"
	"net/http"
)

// GetServerVersion returns the version the server reports. It is empty when
// the server does not report one, which is the case for a development build.
//
// GET /api/config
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

// LoadServerVersion asks the server for its version and keeps it for
// Supports.
func (c *Client) LoadServerVersion(ctx context.Context) error {
	serverVersion, err := c.GetServerVersion(ctx)
	if err != nil {
		return err
	}
	c.serverVersion = serverVersion
	return nil
}

// ServerVersion returns the version LoadServerVersion recorded, or "".
func (c *Client) ServerVersion() string {
	return c.serverVersion
}
