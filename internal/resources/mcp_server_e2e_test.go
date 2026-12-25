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
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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
	created := multicatest.NewState("created")
	renamed := multicatest.NewState("renamed")
	reconfigured := multicatest.NewState("reconfigured")
	steps := []resource.TestStep{
		{Config: mcpServerConfig(name, `{ url = "https://example.com/mcp" }`), ConfigStateChecks: []statecheck.StateCheck{created.Record()}},
		{Config: mcpServerConfig(name+"-2", `{ url = "https://example.com/mcp" }`), ConfigStateChecks: []statecheck.StateCheck{renamed.Record()}},
		{
			Config:            mcpServerConfig(name+"-2", `{ command = "npx", args = ["-y", "example-mcp"] }`),
			ConfigStateChecks: []statecheck.StateCheck{reconfigured.Record()},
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
		Steps:                    steps,
	})

	//* Then
	sameID := statecheck.CompareValue(compare.ValuesSame())
	created.Check(t,
		sameID.AddStateValue("multica_mcp_server.test", tfjsonpath.New("id")),
		statecheck.ExpectKnownValue("multica_mcp_server.test", tfjsonpath.New("transport"), knownvalue.StringExact("http")),
	)
	renamed.Check(t,
		sameID.AddStateValue("multica_mcp_server.test", tfjsonpath.New("id")),
		statecheck.ExpectKnownValue("multica_mcp_server.test", tfjsonpath.New("name"), knownvalue.StringExact(name+"-2")),
	)
	reconfigured.Check(t,
		sameID.AddStateValue("multica_mcp_server.test", tfjsonpath.New("id")),
		statecheck.ExpectKnownValue("multica_mcp_server.test", tfjsonpath.New("transport"), knownvalue.StringExact("stdio")),
	)
	assertDestroyed(t, reconfigured, "multica_mcp_server", getMCPServer)
}

func TestAccMCPServer_DeletedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := testName("mcp-deleted")
	vanished := newRecreation("multica_mcp_server.test")
	steps := vanished.steps(t, mcpServerConfig(name, `{ url = "https://example.com/mcp" }`),
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.MCPServers.Delete(ctx, client.MCPServerID(attribute("id")))
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	vanished.assertRecreated(t)
	assertDestroyed(t, vanished.recreated, "multica_mcp_server", getMCPServer)
}

// getMCPServer is the lookup assertDestroyed runs for multica_mcp_server.
func getMCPServer(ctx context.Context, c *client.Client, id string) error {
	_, err := c.MCPServers.Get(ctx, client.MCPServerID(id))
	return err
}

func TestAccMCPServer_WriteOnlyConfig_StaysOutOfState(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := testName("mcp-wo")
	secrets := []string{"wo-secret-one", "wo-secret-two"}
	applied := []*multicatest.State{multicatest.NewState("version 1"), multicatest.NewState("version 2")}
	steps := []resource.TestStep{}
	for version, secret := range secrets {
		steps = append(steps, resource.TestStep{
			Config: fmt.Sprintf(`
resource "multica_mcp_server" "test" {
  name              = %q
  config_wo         = jsonencode({ url = "https://example.com/mcp", headers = { Authorization = %q } })
  config_wo_version = %d
}
`, name, secret, version+1),
			ConfigStateChecks: []statecheck.StateCheck{applied[version].Record()},
		})
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	for version, secret := range secrets {
		applied[version].Check(t,
			expectNotInState{"multica_mcp_server.test", secret},
			statecheck.ExpectKnownValue("multica_mcp_server.test", tfjsonpath.New("transport"), knownvalue.StringExact("http")),
		)
	}
	assertDestroyed(t, applied[1], "multica_mcp_server", getMCPServer)
}

func TestAccMCPServer_Query_FindsMCPServer(t *testing.T) {
	//* Given
	name := testName("mcp-query")
	var id string
	created := multicatest.NewState("created")
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: mcpServerConfig(name, `{ url = "https://example.com/mcp" }`),
			ConfigStateChecks: []statecheck.StateCheck{
				created.Record(),
				statecheck.ExpectKnownValue("multica_mcp_server.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryStep("multica_mcp_server", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t, expectFinds("multica_mcp_server", idOf(&id))...)
	assertDestroyed(t, created, "multica_mcp_server", getMCPServer)
}
