//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"os"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// agentMCPServerConfig assigns an MCP server to an agent and leaves enabled,
// the assignment's only optional attribute, unset.
func agentMCPServerConfig() string {
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name       = "e2e-unmanaged-agent-mcp"
  runtime_id = %q
}

resource "multica_mcp_server" "test" {
  name   = "e2e-unmanaged-agent-mcp"
  config = jsonencode({ url = "https://example.com/mcp" })
}

resource "multica_agent_mcp_server" "test" {
  agent_id  = multica_agent.test.id
  server_id = multica_mcp_server.test.id
}
`, os.Getenv(e2eRuntimeEnv))
}

// disableAgentMCPServerInMultica disables the assignment through the CLI, as
// a user would in the UI.
func disableAgentMCPServerInMultica(t *testing.T, cli *multicacli.CLI, agentID, serverID *string) func() {
	t.Helper()
	return func() {
		if err := cli.AgentMCPServerDisable(t.Context(), *agentID, *serverID); err != nil {
			t.Fatalf("disabling the MCP server in Multica: %v", err)
		}
	}
}

func TestAgentMCPServer_DisabledInMultica_KeptByApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var agentID, serverID string
	reapplying := multicatest.NewPlan("reapplying")
	reapplied := testlib.NewSnapshot[multicacli.MCPServer]("reapplied")
	config := agentMCPServerConfig()
	steps := []resource.TestStep{
		{
			Config: config,
			ConfigStateChecks: []statecheck.StateCheck{
				testlib.CaptureID("multica_agent.test", &agentID),
				testlib.CaptureID("multica_mcp_server.test", &serverID),
			},
		},
		{
			// The edit is not drift: enabled is unmanaged.
			PreConfig:        disableAgentMCPServerInMultica(t, cli, &agentID, &serverID),
			Config:           config,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{reapplying.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{
				reapplied.RecordFunc(func(ctx context.Context, _ *tfjson.State) (multicacli.MCPServer, error) {
					return cli.AgentMCPServerGet(ctx, agentID, serverID)
				}),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: this test is about the drift, and the acceptance
	// test of the assignment proves its destroy.
	reapplying.Check(t, plancheck.ExpectEmptyPlan())
	reapplied.Check(t, func(server multicacli.MCPServer) []testlib.Field {
		return []testlib.Field{{Name: "enabled", Got: fmt.Sprint(server.Enabled), Want: "false"}}
	})
}
