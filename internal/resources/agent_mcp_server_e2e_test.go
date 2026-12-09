package resources_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// agentMCPServerConfig is an agent and a library server assigned to it.
// enabled is the attribute's HCL value, or "null".
func agentMCPServerConfig(runtimeID, name, enabled string) string {
	return agentMCPServerParents(runtimeID, name) + fmt.Sprintf(`
resource "multica_agent_mcp_server" "test" {
  agent_id  = multica_agent.test.id
  server_id = multica_mcp_server.test.id
  enabled   = %s
}
`, enabled)
}

// agentMCPServerParents is the agent and the library server, unassigned.
func agentMCPServerParents(runtimeID, name string) string {
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name         = %[1]q
  instructions = "Do nothing."
  runtime_id   = %[2]q
}

resource "multica_mcp_server" "test" {
  name   = %[1]q
  config = jsonencode({ url = "https://example.com/mcp" })
}
`, name, runtimeID)
}

func TestAccAgentMCPServer_AssignToggleImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := testName("agent-mcp")
	var assignment assignmentIDs
	assigned := multicatest.NewState("assigned")
	disabled := multicatest.NewState("disabled")
	enabled := multicatest.NewState("enabled")
	disabledInMultica := multicatest.NewState("disabled in Multica")
	unassigned := multicatest.NewSnapshot[serverAssignment]("unassigned")
	steps := []resource.TestStep{
		{
			Config:            agentMCPServerConfig(runtimeID, name, "null"),
			ConfigStateChecks: append(assignment.capture(), assigned.Record()),
		},
		{Config: agentMCPServerConfig(runtimeID, name, "false"), ConfigStateChecks: []statecheck.StateCheck{disabled.Record()}},
		{Config: agentMCPServerConfig(runtimeID, name, "true"), ConfigStateChecks: []statecheck.StateCheck{enabled.Record()}},
		{
			// Disable the assignment in Multica, as the UI does; an apply
			// with enabled unset keeps it disabled.
			Config: agentMCPServerConfig(runtimeID, name, "null"),
			PreConfig: func() {
				setMCPServerAssignmentEnabled(t, assignment.agentID, assignment.serverID, false)
			},
			ConfigStateChecks: []statecheck.StateCheck{disabledInMultica.Record()},
		},
		{
			ResourceName:                         "multica_agent_mcp_server.test",
			ImportState:                          true,
			ImportStateVerify:                    true,
			ImportStateIdFunc:                    importID("multica_agent_mcp_server.test", "agent_id", "server_id"),
			ImportStateVerifyIdentifierAttribute: "agent_id",
		},
		{ResourceName: "multica_agent_mcp_server.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
		{
			// Destroying only the assignment unassigns the server, which stays.
			Config:            agentMCPServerParents(runtimeID, name),
			ConfigStateChecks: []statecheck.StateCheck{unassigned.Record(readAssignment)},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	assigned.Check(t, statecheck.ExpectKnownValue("multica_agent_mcp_server.test", tfjsonpath.New("enabled"), knownvalue.Bool(true)))
	disabled.Check(t, statecheck.ExpectKnownValue("multica_agent_mcp_server.test", tfjsonpath.New("enabled"), knownvalue.Bool(false)))
	enabled.Check(t, statecheck.ExpectKnownValue("multica_agent_mcp_server.test", tfjsonpath.New("enabled"), knownvalue.Bool(true)))
	disabledInMultica.Check(t, statecheck.ExpectKnownValue("multica_agent_mcp_server.test", tfjsonpath.New("enabled"), knownvalue.Bool(false)))
	assertUnassigned(t, unassigned)
	assertAgentMCPServerUnassigned(t, assignment)
}

func TestAccAgentMCPServer_ServerDestroyedUnderIt_Reassigns(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := testName("agent-mcp-gone")
	var assignment assignmentIDs
	reassigning := multicatest.NewPlan("reassigning")
	steps := []resource.TestStep{
		{Config: agentMCPServerConfig(runtimeID, name, "false")},
		{
			// Deleting the server outside Terraform takes the assignment with it.
			PreConfig:         func() { deleteMCPServerNamed(t, name) },
			Config:            agentMCPServerConfig(runtimeID, name, "false"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{reassigning.Record()}},
			ConfigStateChecks: assignment.capture(),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	reassigning.Check(t,
		plancheck.ExpectResourceAction("multica_mcp_server.test", plancheck.ResourceActionCreate),
		plancheck.ExpectResourceAction("multica_agent_mcp_server.test", plancheck.ResourceActionCreate),
	)
	assertAgentMCPServerUnassigned(t, assignment)
}

func TestAccAgentMCPServer_CreateOverExistingAssignment_Refuses(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := testName("agent-mcp-existing")
	var failed multicatest.Errors
	final := multicatest.NewState("left as it was")
	leftAsItWas := multicatest.NewSnapshot[serverAssignment]("left as it was")
	steps := []resource.TestStep{
		{Config: agentMCPServerParents(runtimeID, name)},
		{
			// Assigned and turned off outside Terraform, as in the UI.
			PreConfig: func() { assignDisabledOutsideTerraform(t, name) },
			Config:    agentMCPServerConfig(runtimeID, name, "null"),
		},
		{
			// The refused create left the assignment as it was.
			Config:            agentMCPServerParents(runtimeID, name),
			ConfigStateChecks: []statecheck.StateCheck{final.Record(), leftAsItWas.Record(readAssignment)},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`terraform import multica_agent_mcp_server\.<name>`))
	assertAssignedDisabled(t, leftAsItWas)
	assertDestroyed(t, final, "multica_mcp_server", getMCPServer)
}

// assignDisabledOutsideTerraform assigns the library server called name to
// the agent called name and turns the assignment off.
func assignDisabledOutsideTerraform(t *testing.T, name string) {
	t.Helper()
	multicaClient := requireAcceptanceClient(t)
	agents, err := multicaClient.Agents.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var agentID client.AgentID
	for _, agent := range agents {
		if agent.Name == name {
			agentID = agent.ID
		}
	}
	servers, err := multicaClient.MCPServers.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var serverID client.MCPServerID
	for _, server := range servers {
		if server.Name == name {
			serverID = server.ID
		}
	}
	if agentID == "" || serverID == "" {
		t.Fatalf("no agent or MCP server named %q", name)
	}
	if _, err := multicaClient.MCPServers.Assign(t.Context(), agentID, serverID); err != nil {
		t.Fatal(err)
	}
	if err := multicaClient.MCPServers.SetEnabled(t.Context(), agentID, serverID, false); err != nil {
		t.Fatal(err)
	}
}

// assignmentIDs holds the agent and server of multica_agent_mcp_server.test,
// captured from a step's state.
type assignmentIDs struct{ agentID, serverID string }

// capture returns the checks that capture the assignment's IDs.
func (a *assignmentIDs) capture() []statecheck.StateCheck {
	return []statecheck.StateCheck{
		statecheck.ExpectKnownValue("multica_agent_mcp_server.test", tfjsonpath.New("agent_id"), captureString{into: &a.agentID}),
		statecheck.ExpectKnownValue("multica_agent_mcp_server.test", tfjsonpath.New("server_id"), captureString{into: &a.serverID}),
	}
}

// assertAgentMCPServerUnassigned fails t while the assignment is still on
// its agent after resource.Test has destroyed it.
func assertAgentMCPServerUnassigned(t *testing.T, a assignmentIDs) {
	t.Helper()
	multicaClient := requireAcceptanceClient(t)
	agentID, serverID := client.AgentID(a.agentID), client.MCPServerID(a.serverID)
	if _, err := multicaClient.MCPServers.GetAssignmentEnabled(t.Context(), agentID, serverID); !client.IsNotFound(err) {
		t.Errorf("assignment %s/%s after destroy: err = %v, want 404", agentID, serverID, err)
	}
}

// serverAssignment is whether multica_mcp_server.test exists, and how it is
// assigned to multica_agent.test, on the server.
type serverAssignment struct {
	agentID       client.AgentID
	serverID      client.MCPServerID
	serverErr     error
	enabled       bool
	assignmentErr error
}

// readAssignment looks the server and the assignment up in Multica. The
// lookups' errors are part of what it records.
func readAssignment(ctx context.Context, state *tfjson.State) (serverAssignment, error) {
	agentID, err := multicatest.StateID(state, "multica_agent.test")
	if err != nil {
		return serverAssignment{}, err
	}
	serverID, err := multicatest.StateID(state, "multica_mcp_server.test")
	if err != nil {
		return serverAssignment{}, err
	}
	a := serverAssignment{agentID: client.AgentID(agentID), serverID: client.MCPServerID(serverID)}
	multicaClient, err := acceptanceClient()
	if err != nil {
		return a, err
	}
	_, a.serverErr = multicaClient.MCPServers.Get(ctx, a.serverID)
	a.enabled, a.assignmentErr = multicaClient.MCPServers.GetAssignmentEnabled(ctx, a.agentID, a.serverID)
	return a, nil
}

// assertUnassigned fails t unless the library server existed and was not
// assigned to the agent.
func assertUnassigned(t *testing.T, recorded *multicatest.Snapshot[serverAssignment]) {
	t.Helper()
	a, ok := recorded.Object(t)
	if !ok {
		return
	}
	if a.serverErr != nil {
		t.Errorf("%s: library server %s: %v", recorded.Step(), a.serverID, a.serverErr)
	}
	if !client.IsNotFound(a.assignmentErr) {
		t.Errorf("%s: assignment %s/%s after removal: err = %v, want 404", recorded.Step(), a.agentID, a.serverID, a.assignmentErr)
	}
}

// assertAssignedDisabled fails t unless the server was assigned to the
// agent and turned off.
func assertAssignedDisabled(t *testing.T, recorded *multicatest.Snapshot[serverAssignment]) {
	t.Helper()
	a, ok := recorded.Object(t)
	switch {
	case !ok:
	case a.assignmentErr != nil:
		t.Errorf("%s: assignment %s/%s: %v", recorded.Step(), a.agentID, a.serverID, a.assignmentErr)
	case a.enabled:
		t.Errorf("%s: assignment %s/%s is enabled, want it left disabled", recorded.Step(), a.agentID, a.serverID)
	}
}

// deleteMCPServerNamed deletes the library server called name.
func deleteMCPServerNamed(t *testing.T, name string) {
	t.Helper()
	multicaClient := requireAcceptanceClient(t)
	servers, err := multicaClient.MCPServers.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, server := range servers {
		if server.Name == name {
			if err := multicaClient.MCPServers.Delete(t.Context(), server.ID); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("no MCP server named %q", name)
}

func TestAccAgentMCPServer_Query_FindsAgentMCPServer(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := testName("agent-mcp-query")
	var assignment assignmentIDs
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{Config: agentMCPServerConfig(runtimeID, name, "true"), ConfigStateChecks: assignment.capture()},
		queryStep("multica_agent_mcp_server", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t, expectFinds("multica_agent_mcp_server", map[string]knownvalue.Check{
		"agent_id":      expectCaptured{from: &assignment.agentID},
		"mcp_server_id": expectCaptured{from: &assignment.serverID},
	})...)
	assertAgentMCPServerUnassigned(t, assignment)
}

// setMCPServerAssignmentEnabled toggles the agent's MCP server assignment,
// set outside Terraform as a user would in the UI.
func setMCPServerAssignmentEnabled(t *testing.T, agentID, serverID string, enabled bool) {
	t.Helper()
	multicaClient := requireAcceptanceClient(t)
	if err := multicaClient.MCPServers.SetEnabled(t.Context(), client.AgentID(agentID), client.MCPServerID(serverID), enabled); err != nil {
		t.Fatalf("MCPServers.SetEnabled() error = %v", err)
	}
}
