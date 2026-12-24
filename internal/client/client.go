package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// defaultTimeout bounds a single HTTP request.
const defaultTimeout = 30 * time.Second

// Client talks to one Multica server on behalf of one workspace.
//
// Client only sends requests (see do). The endpoints of each API object live
// in their own service, reached through a field: client.Agents.Get(...).
type Client struct {
	baseURL     string
	token       string
	workspaceID WorkspaceID
	httpClient  *http.Client
	userAgent   string
	// maxRetries bounds how often a retryable request is sent again.
	maxRetries int
	// onRetry is Config.OnRetry, or nil.
	onRetry func(context.Context, Retry)
	// retryBaseDelay is the first backoff wait; tests shorten it.
	retryBaseDelay time.Duration
	// serverVersion is what the server reported to
	// ServerConfigService.LoadVersion, or "" when unknown.
	serverVersion string
	// settingsMutex is held by every write that changes the workspace's
	// settings document; see WorkspacesService.LockSettings.
	settingsMutex sync.Mutex

	// Agents is the /api/agents endpoints (agents.go).
	Agents *AgentsService
	// Autopilots is the /api/autopilots endpoints (autopilots.go).
	Autopilots *AutopilotsService
	// DocFolders is the /api/doc-folders endpoints (doc_folders.go).
	DocFolders *DocFoldersService
	// Docs is the /api/docs endpoints (docs.go).
	Docs *DocsService
	// Files is the /api/upload-file and /api/attachments endpoints (files.go).
	Files *FilesService
	// IssueStatuses is the /api/issue-statuses endpoints (issue_statuses.go).
	IssueStatuses *IssueStatusesService
	// IssueWorkflows is the /api/issue-workflows endpoints (issue_workflows.go).
	IssueWorkflows *IssueWorkflowsService
	// IssueViews is the /api/issue-views endpoints (issue_views.go).
	IssueViews *IssueViewsService
	// Labels is the /api/labels endpoints (labels.go).
	Labels *LabelsService
	// MCPServers is the workspace MCP library and agent assignments (mcp_servers.go).
	MCPServers *MCPServersService
	// Properties is the /api/properties endpoints (properties.go).
	Properties *PropertiesService
	// QuickActions is the /api/quick-actions endpoints (quick_actions.go).
	QuickActions *QuickActionsService
	// Projects is the /api/projects endpoints (projects.go).
	Projects *ProjectsService
	// RuntimeProfiles is the /api/workspaces/{id}/runtime-profiles endpoints
	// (runtime_profiles.go).
	RuntimeProfiles *RuntimeProfilesService
	// Runtimes is the /api/runtimes endpoints (runtimes.go).
	Runtimes *RuntimesService
	// ServerConfig is the /api/config endpoint (server_config.go).
	ServerConfig *ServerConfigService
	// Skills is the /api/skills endpoints (skills.go).
	Skills *SkillsService
	// SystemWakeups is the /api/system-wakeups endpoints (system_wakeups.go).
	SystemWakeups *SystemWakeupsService
	// Squads is the /api/squads endpoints (squads.go).
	Squads *SquadsService
	// Users is the /api/me endpoint (users.go).
	Users *UsersService
	// Workspaces is the /api/workspaces endpoints (workspaces.go).
	Workspaces *WorkspacesService
	// WorkspaceMembers is the workspace's members and invitations
	// (workspace_members.go).
	WorkspaceMembers *WorkspaceMembersService
}

// Config holds the settings needed to build a Client.
type Config struct {
	// ServerURL is the Multica server, for example https://api.multica.ai.
	// It must be an absolute http or https URL.
	ServerURL string
	// Token is a personal access token (mul_...).
	Token string
	// WorkspaceID selects the workspace every request acts on. It is sent
	// as the X-Workspace-ID header.
	WorkspaceID WorkspaceID
	// UserAgent is optional.
	UserAgent string
	// MaxRetries is how many times a GET, PUT, PATCH or DELETE is sent again
	// after a 429, 502, 503 or 504. Nil means DefaultMaxRetries; 0 disables
	// retries. It must not be negative; the provider checks that.
	MaxRetries *int
	// OnRetry is optional; it is called before each retry, so the caller
	// can log it.
	OnRetry func(context.Context, Retry)
	// HTTPClient is optional. Tests use it to point at a fake server.
	HTTPClient *http.Client
}

// New returns a Client for the given configuration.
func New(config Config) (*Client, error) {
	serverURL, err := url.Parse(config.ServerURL)
	if err != nil || (serverURL.Scheme != "http" && serverURL.Scheme != "https") || serverURL.Host == "" {
		return nil, fmt.Errorf("multica client: server URL %q must be an absolute http or https URL", config.ServerURL)
	}
	if config.Token == "" {
		return nil, errors.New("multica client: token is required")
	}
	if config.WorkspaceID == "" {
		return nil, errors.New("multica client: workspace ID is required")
	}

	httpClient := config.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultTimeout}
	}

	userAgent := config.UserAgent
	if userAgent == "" {
		userAgent = "terraform-provider-multica"
	}

	maxRetries := DefaultMaxRetries
	if config.MaxRetries != nil {
		maxRetries = *config.MaxRetries
	}

	client := &Client{
		baseURL:        strings.TrimRight(config.ServerURL, "/"),
		token:          config.Token,
		workspaceID:    config.WorkspaceID,
		httpClient:     httpClient,
		userAgent:      userAgent,
		maxRetries:     maxRetries,
		onRetry:        config.OnRetry,
		retryBaseDelay: time.Second,
	}
	client.Agents = &AgentsService{client: client}
	client.Autopilots = &AutopilotsService{client: client}
	client.DocFolders = &DocFoldersService{client: client}
	client.Docs = &DocsService{client: client}
	client.Files = &FilesService{client: client}
	client.IssueStatuses = &IssueStatusesService{client: client}
	client.IssueWorkflows = &IssueWorkflowsService{client: client}
	client.IssueViews = &IssueViewsService{client: client}
	client.Labels = &LabelsService{client: client}
	client.MCPServers = &MCPServersService{client: client}
	client.Properties = &PropertiesService{client: client}
	client.QuickActions = &QuickActionsService{client: client}
	client.SystemWakeups = &SystemWakeupsService{client: client}
	client.Projects = &ProjectsService{client: client}
	client.RuntimeProfiles = &RuntimeProfilesService{client: client}
	client.Runtimes = &RuntimesService{client: client}
	client.ServerConfig = &ServerConfigService{client: client}
	client.Skills = &SkillsService{client: client}
	client.Squads = &SquadsService{client: client}
	client.Users = &UsersService{client: client}
	client.Workspaces = &WorkspacesService{client: client}
	client.WorkspaceMembers = &WorkspaceMembersService{client: client}
	return client, nil
}

// WorkspaceID returns the workspace this client acts on.
func (c *Client) WorkspaceID() WorkspaceID {
	return c.workspaceID
}

// ServerVersion returns the version ServerConfigService.LoadVersion recorded,
// or "".
func (c *Client) ServerVersion() string {
	return c.serverVersion
}

// do sends one request and decodes a JSON response into out.
//
// body is encoded as JSON when it is not nil. out may be nil when the caller
// does not need the response body. A non-2xx status becomes an *APIError.
func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	if body == nil {
		return c.send(ctx, rawRequest{method: method, path: path}, out)
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode %s %s request: %w", method, path, err)
	}
	request := rawRequest{
		method:      method,
		path:        path,
		contentType: "application/json",
		body:        encoded,
	}
	return c.send(ctx, request, out)
}

// rawRequest is a request whose body is already encoded.
type rawRequest struct {
	method string
	path   string
	// contentType is sent only with a body.
	contentType string
	body        []byte
	// clientCapabilities is sent as X-Client-Capabilities when not "".
	clientCapabilities string
}

// send sends a request and decodes a JSON response into out, as do does.
// A retryable request that meets a transient status is sent again, up to
// maxRetries times, while ctx lasts.
func (c *Client) send(ctx context.Context, raw rawRequest, out any) error {
	for attempt := 1; ; attempt++ {
		header, err := c.sendOnce(ctx, raw, out)
		var apiErr *APIError
		if attempt > c.maxRetries || !retryable(raw.method) ||
			!errors.As(err, &apiErr) || !transientStatus(apiErr.StatusCode) {
			return err
		}
		retry := Retry{
			Method:  raw.method,
			Path:    raw.path,
			Status:  apiErr.StatusCode,
			Attempt: attempt,
			Delay:   retryDelay(header, attempt, c.retryBaseDelay),
		}
		if c.onRetry != nil {
			c.onRetry(ctx, retry)
		}
		// The API error, not the context's, is what the user can act on.
		if waitToRetry(ctx, retry.Delay) != nil {
			return err
		}
	}
}

// sendOnce sends the request once and returns the response headers, which
// send reads Retry-After from.
func (c *Client) sendOnce(ctx context.Context, raw rawRequest, out any) (http.Header, error) {
	method, path := raw.method, raw.path
	var requestBody io.Reader
	if raw.body != nil {
		requestBody = bytes.NewReader(raw.body)
	}

	request, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, requestBody)
	if err != nil {
		return nil, fmt.Errorf("build %s %s request: %w", method, path, err)
	}
	// Same headers as the official CLI (server/internal/cli/client.go, setHeaders).
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set("X-Workspace-ID", string(c.workspaceID))
	request.Header.Set("User-Agent", c.userAgent)
	request.Header.Set("Accept", "application/json")
	if raw.body != nil {
		request.Header.Set("Content-Type", raw.contentType)
	}
	if raw.clientCapabilities != "" {
		request.Header.Set("X-Client-Capabilities", raw.clientCapabilities)
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	// The body is read in full below; a failed close loses nothing the caller needs.
	defer func() { _ = response.Body.Close() }()

	responseBody, err := io.ReadAll(response.Body)
	if err != nil {
		return response.Header, fmt.Errorf("read %s %s response: %w", method, path, err)
	}

	if response.StatusCode < 200 || response.StatusCode > 299 {
		return response.Header, newAPIError(method, path, response.StatusCode, responseBody)
	}

	if out == nil || len(responseBody) == 0 {
		return response.Header, nil
	}
	if err := json.Unmarshal(responseBody, out); err != nil {
		return response.Header, fmt.Errorf("decode %s %s response: %w", method, path, err)
	}
	return response.Header, nil
}

// findInList returns the first item that matches, or nil when none does. A
// getter for an object the server has no endpoint for lists, picks the object
// with this, and answers notFoundInList for nil.
func findInList[T any](items []T, matches func(T) bool) *T {
	for i := range items {
		if matches(items[i]) {
			return &items[i]
		}
	}
	return nil
}
