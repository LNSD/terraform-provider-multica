package resources_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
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
	name := fmt.Sprintf("tf-acc-agent-mcp-%d", os.Getpid())
	var agentID, serverID string
	steps := []resource.TestStep{
		{
			Config: agentMCPServerConfig(runtimeID, name, "null"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent_mcp_server.test", tfjsonpath.New("agent_id"), captureString{into: &agentID}),
				statecheck.ExpectKnownValue("multica_agent_mcp_server.test", tfjsonpath.New("server_id"), captureString{into: &serverID}),
				statecheck.ExpectKnownValue("multica_agent_mcp_server.test", tfjsonpath.New("enabled"), knownvalue.Bool(true)),
			},
		},
		{
			Config: agentMCPServerConfig(runtimeID, name, "false"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent_mcp_server.test", tfjsonpath.New("enabled"), knownvalue.Bool(false)),
			},
		},
		{
			Config: agentMCPServerConfig(runtimeID, name, "true"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent_mcp_server.test", tfjsonpath.New("enabled"), knownvalue.Bool(true)),
			},
		},
		{
			// Disable the assignment in Multica, as the UI does; an apply
			// with enabled unset keeps it disabled.
			Config: agentMCPServerConfig(runtimeID, name, "null"),
			PreConfig: func() {
				setMCPServerAssignmentEnabled(t, agentID, serverID, false)
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent_mcp_server.test", tfjsonpath.New("enabled"), knownvalue.Bool(false)),
			},
		},
		{
			ResourceName:                         "multica_agent_mcp_server.test",
			ImportState:                          true,
			ImportStateVerify:                    true,
			ImportStateIdFunc:                    agentMCPServerImportID,
			ImportStateVerifyIdentifierAttribute: "agent_id",
		},
		{
			ResourceName:    "multica_agent_mcp_server.test",
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
		},
		{
			// Destroying only the assignment unassigns the server, which stays.
			Config:            agentMCPServerParents(runtimeID, name),
			ConfigStateChecks: []statecheck.StateCheck{expectUnassigned{}},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkAgentMCPServerUnassigned,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

func TestAccAgentMCPServer_ServerDestroyedUnderIt_Reassigns(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-agent-mcp-gone-%d", os.Getpid())
	steps := []resource.TestStep{
		{Config: agentMCPServerConfig(runtimeID, name, "false")},
		{
			// Deleting the server outside Terraform takes the assignment with it.
			PreConfig: func() { deleteMCPServerNamed(t, name) },
			Config:    agentMCPServerConfig(runtimeID, name, "false"),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_mcp_server.test", plancheck.ResourceActionCreate),
					plancheck.ExpectResourceAction("multica_agent_mcp_server.test", plancheck.ResourceActionCreate),
				},
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkAgentMCPServerUnassigned,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's checks and failed t on a mismatch.
}

func TestAccAgentMCPServer_CreateOverExistingAssignment_Refuses(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-agent-mcp-existing-%d", os.Getpid())
	steps := []resource.TestStep{
		{Config: agentMCPServerParents(runtimeID, name)},
		{
			// Assigned and turned off outside Terraform, as in the UI.
			PreConfig:   func() { assignDisabledOutsideTerraform(t, name) },
			Config:      agentMCPServerConfig(runtimeID, name, "null"),
			ExpectError: regexp.MustCompile(`terraform import multica_agent_mcp_server\.<name>`),
		},
		{
			// The refused create left the assignment as it was.
			Config:            agentMCPServerParents(runtimeID, name),
			ConfigStateChecks: []statecheck.StateCheck{expectAssignedDisabled{}},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

// assignDisabledOutsideTerraform assigns the library server called name to
// the agent called name and turns the assignment off.
func assignDisabledOutsideTerraform(t *testing.T, name string) {
	t.Helper()
	multicaClient, err := acceptanceClient()
	if err != nil {
		t.Fatal(err)
	}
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

// expectAssignedDisabled is a statecheck.StateCheck that fails unless
// multica_mcp_server.test is assigned to multica_agent.test and turned off.
type expectAssignedDisabled struct{}

// CheckState looks the assignment up in Multica.
func (expectAssignedDisabled) CheckState(ctx context.Context, req statecheck.CheckStateRequest, resp *statecheck.CheckStateResponse) {
	ids := map[string]string{}
	for _, r := range req.State.Values.RootModule.Resources {
		if id, ok := r.AttributeValues["id"].(string); ok {
			ids[r.Address] = id
		}
	}
	multicaClient, err := acceptanceClient()
	if err != nil {
		resp.Error = err
		return
	}
	agentID := client.AgentID(ids["multica_agent.test"])
	serverID := client.MCPServerID(ids["multica_mcp_server.test"])
	enabled, err := multicaClient.MCPServers.GetAssignmentEnabled(ctx, agentID, serverID)
	if err != nil {
		resp.Error = fmt.Errorf("assignment %s/%s: %w", agentID, serverID, err)
		return
	}
	if enabled {
		resp.Error = fmt.Errorf("assignment %s/%s is enabled, want it left disabled", agentID, serverID)
	}
}

// agentMCPServerImportID is the import ID of multica_agent_mcp_server.test.
func agentMCPServerImportID(s *terraform.State) (string, error) {
	rs, ok := s.RootModule().Resources["multica_agent_mcp_server.test"]
	if !ok {
		return "", fmt.Errorf("multica_agent_mcp_server.test not in state")
	}
	return rs.Primary.Attributes["agent_id"] + "/" + rs.Primary.Attributes["server_id"], nil
}

// checkAgentMCPServerUnassigned fails while an assignment from the final
// state is still on its agent.
func checkAgentMCPServerUnassigned(s *terraform.State) error {
	multicaClient, err := acceptanceClient()
	if err != nil {
		return err
	}
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "multica_agent_mcp_server" {
			continue
		}
		agentID := client.AgentID(rs.Primary.Attributes["agent_id"])
		serverID := client.MCPServerID(rs.Primary.Attributes["server_id"])
		if _, err := multicaClient.MCPServers.GetAssignmentEnabled(context.Background(), agentID, serverID); !client.IsNotFound(err) {
			return fmt.Errorf("assignment %s/%s after destroy: err = %v, want 404", agentID, serverID, err) //nolint:errorlint // err may be nil, and the message only reports it
		}
	}
	return nil
}

// deleteMCPServerNamed deletes the library server called name.
func deleteMCPServerNamed(t *testing.T, name string) {
	t.Helper()
	multicaClient, err := acceptanceClient()
	if err != nil {
		t.Fatal(err)
	}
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

// expectUnassigned is a statecheck.StateCheck that fails unless
// multica_mcp_server.test exists and is not assigned to multica_agent.test.
type expectUnassigned struct{}

// CheckState looks both up in Multica.
func (expectUnassigned) CheckState(ctx context.Context, req statecheck.CheckStateRequest, resp *statecheck.CheckStateResponse) {
	ids := map[string]string{}
	for _, r := range req.State.Values.RootModule.Resources {
		if id, ok := r.AttributeValues["id"].(string); ok {
			ids[r.Address] = id
		}
	}
	multicaClient, err := acceptanceClient()
	if err != nil {
		resp.Error = err
		return
	}
	serverID := client.MCPServerID(ids["multica_mcp_server.test"])
	if _, err := multicaClient.MCPServers.Get(ctx, serverID); err != nil {
		resp.Error = fmt.Errorf("library server %s: %w", serverID, err)
		return
	}
	agentID := client.AgentID(ids["multica_agent.test"])
	if _, err := multicaClient.MCPServers.GetAssignmentEnabled(ctx, agentID, serverID); !client.IsNotFound(err) {
		resp.Error = fmt.Errorf("assignment %s/%s after removal: err = %v, want 404", agentID, serverID, err) //nolint:errorlint // err may be nil, and the message only reports it
	}
}

func TestAccAgentMCPServer_Query_FindsAgentMCPServer(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-agent-mcp-query-%d", os.Getpid())
	var agentID, serverID string
	steps := []resource.TestStep{
		{
			Config: agentMCPServerConfig(runtimeID, name, "true"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent_mcp_server.test", tfjsonpath.New("agent_id"), captureString{into: &agentID}),
				statecheck.ExpectKnownValue("multica_agent_mcp_server.test", tfjsonpath.New("server_id"), captureString{into: &serverID}),
			},
		},
		queryFinds("multica_agent_mcp_server", map[string]knownvalue.Check{
			"agent_id":      expectCaptured{from: &agentID},
			"mcp_server_id": expectCaptured{from: &serverID},
		}),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		CheckDestroy:             checkAgentMCPServerUnassigned,
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run the query checks and failed t on a mismatch.
}

// setMCPServerAssignmentEnabled toggles the agent's MCP server assignment,
// set outside Terraform as a user would in the UI.
func setMCPServerAssignmentEnabled(t *testing.T, agentID, serverID string, enabled bool) {
	t.Helper()
	multicaClient, err := acceptanceClient()
	if err != nil {
		t.Fatalf("acceptanceClient() error = %v", err)
	}
	if err := multicaClient.MCPServers.SetEnabled(t.Context(), client.AgentID(agentID), client.MCPServerID(serverID), enabled); err != nil {
		t.Fatalf("MCPServers.SetEnabled() error = %v", err)
	}
}
