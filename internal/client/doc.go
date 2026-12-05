// Package client is a hand-written client for the Multica REST API, the
// API the Multica web app and the official `multica` CLI use.
//
// # Source of truth
//
// Multica publishes no OpenAPI document for this API. The only upstream spec,
// server/pkg/publicapi/v1/openapi.yaml, describes the separate Plugin API.
// Everything here is derived from the Multica server source at the release in
// UPSTREAM_VERSION:
//
//   - routes:    server/cmd/server/router.go
//   - handlers:  server/internal/handler/*.go
//   - transport: server/internal/cli/client.go (the official CLI client)
//
// The upstream packages are internal, so they are copied rather than
// imported.
//
// # Upstream traceability
//
// Each copied type and each endpoint method records its upstream origin in
// a directive comment, which godoc does not show:
//
//	//upstream:type AgentResponse     the struct a type's JSON fields come from
//	//upstream:handler GetAgent       the handler method an endpoint calls
//	//upstream:func writeError        an upstream function relied on
//	//upstream:since v0.14.0          on a field: only in releases from v0.14.0
//
// The directives are the only record of where things come from. The upstream
// contract test (upstream_contract_test.go) checks each one against every
// supported Multica release in CI, and generates UPSTREAM.md, an index with a
// link to every upstream declaration at the pinned release.
//
// # Authentication and workspace
//
// Every request carries two headers:
//
//   - Authorization: Bearer <token>, a personal access token (mul_...).
//   - X-Workspace-ID: <workspace UUID>. Workspace-scoped endpoints such as
//     /api/agents act on this workspace only.
//
// # Errors
//
// A non-2xx response becomes an *APIError. The server's error body is
// {"error": "<message>", "code": "<optional machine code>"}. Use IsNotFound to
// detect a deleted object (HTTP 404).
//
// # Update semantics
//
// Update requests use pointer fields. A nil pointer is omitted from the JSON
// body and the server leaves that field unchanged; a non-nil pointer sets it,
// and a pointer to "" clears a string field where the server allows it.
//
// Some endpoints replace a whole collection instead (for example an agent's
// environment variables or skill bindings). Anything not in the new value is
// removed, so callers must send the full desired state.
//
// # Types
//
// Invalid input should not be expressible:
//
//   - IDs have their own types (AgentID, RuntimeID, ...; ids.go), so one kind
//     of ID cannot be passed where another is expected.
//   - Values that must go together are one type with private fields and
//     constructors, for example Permission (PrivatePermission,
//     PublicPermission) and InvocationTarget (WorkspaceTarget, MemberTarget,
//     TeamTarget). Where the wire format splits such a value, the request's
//     MarshalJSON writes it out.
//   - Fixed value sets are named string types with constants (AgentStatus,
//     PermissionMode). Timestamps are time.Time.
//   - Response fields that only restate another field (runtime_bound,
//     visibility) are not decoded, so the two cannot disagree.
//
// Responses are decoded as the server sends them, without validation, so a
// value added by a newer server still decodes.
//
// # Structure
//
//   - client.go: Client, which only sends requests (authentication headers,
//     JSON encoding, error mapping). It knows no endpoints.
//   - errors.go: APIError and IsNotFound.
//   - version.go: the supported-version policy. server_config.go: asking a
//     server for its version.
//   - One file per API object with a service type holding its endpoints,
//     for example agents.go (AgentsService, reached as Client.Agents).
//
// # Adding a resource
//
// The client grows with the provider: each resource adds only the endpoints
// it uses, following agents.go. Adding one does not change existing files,
// except for registering the service on Client:
//
//  1. A new file for the API object (projects.go) with:
//     - its request and response types, copied from the upstream handler,
//     every field documented, following the rules under Types, and each
//     marked //upstream:type;
//     - a service type (ProjectsService) with one method per endpoint,
//     built on Client.do, documenting the HTTP method, path and response
//     shape, and marked //upstream:handler.
//  2. A field on Client (Projects *ProjectsService) and one line in New to
//     set it.
//  3. Unit tests against httptest.
//  4. Regenerate UPSTREAM.md (see upstream_contract_test.go). The contract
//     test picks up the new directives by itself; nothing else to register.
package client
