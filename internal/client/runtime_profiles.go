package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// RuntimeProfile defines a custom runtime on one machine: the command its
// daemon launches and the arguments every agent on the runtime inherits. The
// daemon registers a runtime from each enabled profile bound to it.
//
// Only the fields the provider needs are decoded.
//
//upstream:type RuntimeProfileResponse
type RuntimeProfile struct {
	// ID is the profile's UUID.
	ID RuntimeProfileID `json:"id"`
	// DaemonID identifies the machine the profile is bound to. It cannot
	// change once set.
	DaemonID *DaemonID `json:"daemon_id"`
	// DisplayName is unique in the workspace.
	DisplayName string `json:"display_name"`
	// RuntimeType is the compatibility target, for example "claude". It
	// cannot change.
	RuntimeType string `json:"runtime_type"`
	// ProtocolFamily follows from RuntimeType. Read only.
	ProtocolFamily string `json:"protocol_family"`
	// CommandName is the executable the daemon resolves on the machine's
	// PATH.
	CommandName string `json:"command_name"`
	// Description is a free-text summary, nil when never set.
	Description *string `json:"description"`
	// FixedArgs are the arguments every agent on the runtime inherits. The
	// server always sends a list, empty when there are none.
	FixedArgs []string `json:"fixed_args"`
	// Enabled tells the daemon whether to register the runtime.
	Enabled bool `json:"enabled"`
}

// CreateRuntimeProfileRequest is the body of POST
// /api/workspaces/{id}/runtime-profiles. Fields mean the same as on
// RuntimeProfile. DaemonID is always sent: without it the server guesses a
// machine from the token's owner.
//
//upstream:type createRuntimeProfileRequest
type CreateRuntimeProfileRequest struct {
	DaemonID    DaemonID `json:"daemon_id"`
	DisplayName string   `json:"display_name"`
	RuntimeType string   `json:"runtime_type"`
	CommandName string   `json:"command_name"`
	Description *string  `json:"description,omitempty"`
	FixedArgs   []string `json:"fixed_args"`
	Enabled     *bool    `json:"enabled,omitempty"`
}

// UpdateRuntimeProfileRequest is the body of PATCH
// /api/workspaces/{id}/runtime-profiles/{profileId}. A nil field is left
// unchanged (see the package docs). The machine, runtime type and protocol
// family cannot change, so they are not here.
//
//upstream:type updateRuntimeProfileRequest
type UpdateRuntimeProfileRequest struct {
	DisplayName *string `json:"display_name,omitempty"`
	CommandName *string `json:"command_name,omitempty"`
	Description *string `json:"description,omitempty"`
	// FixedArgs pointing to an empty slice clears the arguments.
	FixedArgs *[]string `json:"fixed_args,omitempty"`
	Enabled   *bool     `json:"enabled,omitempty"`
}

// RuntimeProfilesService is the /api/workspaces/{id}/runtime-profiles
// endpoints, for the client's workspace. Reach it as Client.RuntimeProfiles.
// Only workspace owners and admins can change profiles.
type RuntimeProfilesService struct {
	client *Client
}

func runtimeProfilesPath(workspaceID WorkspaceID) string {
	return workspacePath(workspaceID) + "/runtime-profiles"
}

func runtimeProfilePath(workspaceID WorkspaceID, id RuntimeProfileID) string {
	return runtimeProfilesPath(workspaceID) + "/" + url.PathEscape(string(id))
}

// List returns every runtime profile in the workspace.
//
// GET /api/workspaces/{id}/runtime-profiles
//
//upstream:handler ListRuntimeProfiles
func (s *RuntimeProfilesService) List(ctx context.Context) ([]RuntimeProfile, error) {
	var response struct {
		Profiles []RuntimeProfile `json:"runtime_profiles"`
	}
	if err := s.client.do(ctx, http.MethodGet, runtimeProfilesPath(s.client.workspaceID), nil, &response); err != nil {
		return nil, fmt.Errorf("list runtime profiles: %w", err)
	}
	return response.Profiles, nil
}

// Get returns the profile with the given ID. A missing profile is a 404
// (IsNotFound).
//
// GET /api/workspaces/{id}/runtime-profiles/{profileId}
//
//upstream:handler GetRuntimeProfile
func (s *RuntimeProfilesService) Get(ctx context.Context, id RuntimeProfileID) (*RuntimeProfile, error) {
	var profile RuntimeProfile
	if err := s.client.do(ctx, http.MethodGet, runtimeProfilePath(s.client.workspaceID, id), nil, &profile); err != nil {
		return nil, fmt.Errorf("get runtime profile %q: %w", id, err)
	}
	return &profile, nil
}

// Create adds a profile and returns it. A display name already in use is a
// 409; an unsupported runtime type or a machine with no registered local
// runtime is a 400.
//
// POST /api/workspaces/{id}/runtime-profiles
//
//upstream:handler CreateRuntimeProfile
func (s *RuntimeProfilesService) Create(ctx context.Context, request CreateRuntimeProfileRequest) (*RuntimeProfile, error) {
	var profile RuntimeProfile
	if err := s.client.do(ctx, http.MethodPost, runtimeProfilesPath(s.client.workspaceID), request, &profile); err != nil {
		return nil, fmt.Errorf("create runtime profile %q: %w", request.DisplayName, err)
	}
	return &profile, nil
}

// Update changes the non-nil fields of request and returns the profile. A
// display name already in use is a 409. From v0.19.0 the server also answers
// 409, with code runtime_delete_busy, when another operation holds the
// profile's runtimes, but only to a request that changes the machine, which
// UpdateRuntimeProfileRequest cannot.
//
// PATCH /api/workspaces/{id}/runtime-profiles/{profileId}
//
//upstream:handler UpdateRuntimeProfile
func (s *RuntimeProfilesService) Update(ctx context.Context, id RuntimeProfileID, request UpdateRuntimeProfileRequest) (*RuntimeProfile, error) {
	var profile RuntimeProfile
	if err := s.client.do(ctx, http.MethodPatch, runtimeProfilePath(s.client.workspaceID, id), request, &profile); err != nil {
		return nil, fmt.Errorf("update runtime profile %q: %w", id, err)
	}
	return &profile, nil
}

// Delete removes the profile and the runtimes registered from it. It is a
// 409, naming the agents, while active agents are bound to those runtimes.
// From v0.19.0 it is also a 409, with code runtime_delete_busy, while another
// operation holds those runtimes; a later attempt can succeed. An unknown ID
// is a 404 (IsNotFound).
//
// DELETE /api/workspaces/{id}/runtime-profiles/{profileId}
//
//upstream:handler DeleteRuntimeProfile
func (s *RuntimeProfilesService) Delete(ctx context.Context, id RuntimeProfileID) error {
	if err := s.client.do(ctx, http.MethodDelete, runtimeProfilePath(s.client.workspaceID, id), nil, nil); err != nil {
		return fmt.Errorf("delete runtime profile %q: %w", id, err)
	}
	return nil
}
