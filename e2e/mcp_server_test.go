//go:build e2e

package e2e

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// mcpServerWriteOnlyConfig declares an MCP server whose config is write-only,
// so a change made to it in Multica is kept until the version changes.
func mcpServerWriteOnlyConfig(name string) string {
	return fmt.Sprintf(`
resource "multica_mcp_server" "test" {
  name              = %q
  config_wo         = jsonencode({ url = "https://example.com/mcp" })
  config_wo_version = 1
}
`, name)
}

// editMCPServerInMultica replaces the entry of the MCP server *id through the
// CLI, as a user would in the UI.
func editMCPServerInMultica(t *testing.T, cli *multicacli.CLI, id *string) func() {
	t.Helper()
	return func() {
		if err := cli.MCPServerUpdate(t.Context(), *id, "--server-config", `{"command":"npx"}`); err != nil {
			t.Fatalf("editing the MCP server in Multica: %v", err)
		}
	}
}

// expectMCPServerEditsKept expects the server to keep what
// editMCPServerInMultica set. Multica never returns the entry, only its
// transport: http as configured, stdio as edited.
func expectMCPServerEditsKept(server multicacli.MCPServer) []testlib.Field {
	return []testlib.Field{
		{Name: "name", Got: server.Name, Want: "e2e-unmanaged-mcp-renamed"},
		{Name: "transport", Got: server.Transport, Want: "stdio"},
	}
}

func TestMCPServer_WriteOnlyConfigChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var id string
	final := multicatest.NewState("renamed")
	renaming := multicatest.NewPlan("renaming")
	renamed := testlib.NewSnapshot[multicacli.MCPServer]("renamed")
	steps := []resource.TestStep{
		{
			Config:            mcpServerWriteOnlyConfig("e2e-unmanaged-mcp"),
			ConfigStateChecks: []statecheck.StateCheck{testlib.CaptureID("multica_mcp_server.test", &id)},
		},
		{
			// Renaming is an update in place, which must not send the
			// write-only config again.
			PreConfig:         editMCPServerInMultica(t, cli, &id),
			Config:            mcpServerWriteOnlyConfig("e2e-unmanaged-mcp-renamed"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{renaming.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{renamed.Record("multica_mcp_server.test", cli.MCPServerGet), final.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	renaming.Check(t, expectUpdateInPlace("multica_mcp_server.test")...)
	renamed.Check(t, expectMCPServerEditsKept)
	testlib.AssertDestroyed(t, final, "multica_mcp_server", cli.MCPServerGet)
}
