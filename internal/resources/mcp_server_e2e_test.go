package resources_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func mcpServerConfig(name, config string) string {
	return fmt.Sprintf(`
resource "multica_mcp_server" "test" {
  name   = %q
  config = jsonencode(%s)
}
`, name, config)
}

func TestAccMCPServer_CreateRenameReconfigureImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := testName("mcp")
	sameID := statecheck.CompareValue(compare.ValuesSame())
	steps := []resource.TestStep{
		{
			Config: mcpServerConfig(name, `{ url = "https://example.com/mcp" }`),
			ConfigStateChecks: []statecheck.StateCheck{
				sameID.AddStateValue("multica_mcp_server.test", tfjsonpath.New("id")),
				statecheck.ExpectKnownValue("multica_mcp_server.test", tfjsonpath.New("transport"), knownvalue.StringExact("http")),
			},
		},
		{
			Config: mcpServerConfig(name+"-2", `{ url = "https://example.com/mcp" }`),
			ConfigStateChecks: []statecheck.StateCheck{
				sameID.AddStateValue("multica_mcp_server.test", tfjsonpath.New("id")),
				statecheck.ExpectKnownValue("multica_mcp_server.test", tfjsonpath.New("name"), knownvalue.StringExact(name+"-2")),
			},
		},
		{
			Config: mcpServerConfig(name+"-2", `{ command = "npx", args = ["-y", "example-mcp"] }`),
			ConfigStateChecks: []statecheck.StateCheck{
				sameID.AddStateValue("multica_mcp_server.test", tfjsonpath.New("id")),
				statecheck.ExpectKnownValue("multica_mcp_server.test", tfjsonpath.New("transport"), knownvalue.StringExact("stdio")),
			},
		},
		{
			ResourceName:      "multica_mcp_server.test",
			ImportState:       true,
			ImportStateVerify: true,
			// Multica never returns config, so an import leaves it empty.
			ImportStateVerifyIgnore: []string{"config"},
		},
		{
			// The import has no config, so the plan writes the configured one.
			ResourceName:       "multica_mcp_server.test",
			ImportState:        true,
			ImportStateKind:    resource.ImportBlockWithResourceIdentity,
			ExpectNonEmptyPlan: true,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkMCPServerDestroyed(t),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

// getMCPServer is the lookup checkDestroyed runs for multica_mcp_server.
func getMCPServer(ctx context.Context, c *client.Client, id string) error {
	_, err := c.MCPServers.Get(ctx, client.MCPServerID(id))
	return err
}

// checkMCPServerDestroyed is the CheckDestroy of every multica_mcp_server test.
func checkMCPServerDestroyed(t *testing.T) resource.TestCheckFunc {
	t.Helper()
	return checkDestroyed(t, "multica_mcp_server", getMCPServer)
}

func TestAccMCPServer_WriteOnlyConfig_StaysOutOfState(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := testName("mcp-wo")
	steps := []resource.TestStep{}
	for version, secret := range []string{"wo-secret-one", "wo-secret-two"} {
		steps = append(steps, resource.TestStep{
			Config: fmt.Sprintf(`
resource "multica_mcp_server" "test" {
  name              = %q
  config_wo         = jsonencode({ url = "https://example.com/mcp", headers = { Authorization = %q } })
  config_wo_version = %d
}
`, name, secret, version+1),
			ConfigStateChecks: []statecheck.StateCheck{
				expectNotInState{"multica_mcp_server.test", secret},
				statecheck.ExpectKnownValue("multica_mcp_server.test", tfjsonpath.New("transport"), knownvalue.StringExact("http")),
			},
		})
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkMCPServerDestroyed(t),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's checks and failed t on a mismatch.
}

func TestAccMCPServer_Query_FindsMCPServer(t *testing.T) {
	//* Given
	name := testName("mcp-query")
	var id string
	steps := []resource.TestStep{
		{
			Config: mcpServerConfig(name, `{ url = "https://example.com/mcp" }`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_mcp_server.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryFinds("multica_mcp_server", idOf(&id)),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkMCPServerDestroyed(t),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run the query checks and failed t on a mismatch.
}
