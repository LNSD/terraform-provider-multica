package client

import (
	"context"
	"fmt"
	"net/http"
)

// ServerConfigService is the /api/config endpoint. Reach it as
// Client.ServerConfig.
type ServerConfigService struct {
	client *Client
}

// getVersion returns the version the server reports. It is empty when
// the server does not report one, which is the case for a development build.
//
// GET /api/config
//
//upstream:handler GetConfig
func (s *ServerConfigService) getVersion(ctx context.Context) (string, error) {
	var response struct {
		ServerVersion string `json:"server_version"`
	}
	if err := s.client.do(ctx, http.MethodGet, "/api/config", nil, &response); err != nil {
		return "", fmt.Errorf("get server version: %w", err)
	}
	return response.ServerVersion, nil
}

// LoadVersion asks the server for its version and keeps it for
// Client.ServerVersion and Client.Supports.
func (s *ServerConfigService) LoadVersion(ctx context.Context) error {
	serverVersion, err := s.getVersion(ctx)
	if err != nil {
		return err
	}
	s.client.serverVersion = serverVersion
	return nil
}
