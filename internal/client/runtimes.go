package client

import (
	"context"
	"fmt"
	"net/http"
)

// RuntimeMode is where a runtime runs.
type RuntimeMode string

const (
	// RuntimeModeLocal runs on a machine with a Multica daemon.
	RuntimeModeLocal RuntimeMode = "local"
	// RuntimeModeCloud runs in the cloud.
	RuntimeModeCloud RuntimeMode = "cloud"
)

// RuntimeStatus is whether a runtime is connected to Multica.
type RuntimeStatus string

const (
	// RuntimeStatusOnline is connected.
	RuntimeStatusOnline RuntimeStatus = "online"
	// RuntimeStatusOffline is not connected.
	RuntimeStatusOffline RuntimeStatus = "offline"
)

// RuntimeVisibility is who can see a runtime.
type RuntimeVisibility string

const (
	// RuntimeVisibilityPrivate is seen by the owner and the members the
	// runtime is shared with.
	RuntimeVisibilityPrivate RuntimeVisibility = "private"
	// RuntimeVisibilityPublic is seen by every workspace member.
	RuntimeVisibilityPublic RuntimeVisibility = "public"
)

// Runtime is an agent runtime registered in the workspace: one agent CLI
// (provider) on one machine, reported by a Multica daemon.
//
// Only the fields the provider needs are decoded.
//
//upstream:type AgentRuntimeResponse
type Runtime struct {
	// ID is the runtime's UUID.
	ID RuntimeID `json:"id"`
	// WorkspaceID is the UUID of the workspace the runtime belongs to.
	WorkspaceID WorkspaceID `json:"workspace_id"`
	// DaemonID identifies the machine whose daemon registered the runtime,
	// nil for a cloud runtime.
	DaemonID *DaemonID `json:"daemon_id"`
	// Name is the name the daemon proposed for the runtime.
	Name string `json:"name"`
	// CustomName is a display name a user set, or nil when the runtime
	// still uses Name. See DisplayName.
	CustomName *string `json:"custom_name"`
	// RuntimeMode is where the runtime runs.
	RuntimeMode RuntimeMode `json:"runtime_mode"`
	// Provider is the agent CLI behind the runtime, for example "claude" or
	// "codex".
	Provider string `json:"provider"`
	// Status is whether the runtime is connected. Read only.
	Status RuntimeStatus `json:"status"`
	// OwnerID is the UUID of the member who owns the runtime.
	OwnerID *MemberID `json:"owner_id"`
	// Visibility is who can see the runtime.
	Visibility RuntimeVisibility `json:"visibility"`
}

// DisplayName is the name Multica shows for the runtime: CustomName when a
// user set one, otherwise Name.
func (r Runtime) DisplayName() string {
	if r.CustomName != nil && *r.CustomName != "" {
		return *r.CustomName
	}
	return r.Name
}

// RuntimesService is the /api/runtimes endpoints. Reach it as Client.Runtimes.
type RuntimesService struct {
	client *Client
}

// List returns the workspace's runtimes the token's member can see: every
// runtime for a workspace owner or admin, otherwise the public ones and the
// member's own.
//
// The response is a JSON array.
//
// GET /api/runtimes
//
//upstream:handler ListAgentRuntimes
func (s *RuntimesService) List(ctx context.Context) ([]Runtime, error) {
	var runtimes []Runtime
	if err := s.client.do(ctx, http.MethodGet, "/api/runtimes", nil, &runtimes); err != nil {
		return nil, fmt.Errorf("list runtimes: %w", err)
	}
	return runtimes, nil
}
