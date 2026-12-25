package datasources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestAccMCPServer_LookupByName_FindsTheServer(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	config := fmt.Sprintf(`
resource "multica_mcp_server" "test" {
  name   = %q
  config = jsonencode({ url = "https://docs.example.com/mcp" })
}

data "multica_mcp_server" "test" {
  name       = multica_mcp_server.test.name
  depends_on = [multica_mcp_server.test]
}
`, multicatest.Name("mcp"))

	applied := multicatest.NewState("applied")
	steps := []resource.TestStep{{Config: config, ConfigStateChecks: []statecheck.StateCheck{applied.Record()}}}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: each resource's own test proves its destroy;
	// this test is about the lookup.
	applied.Check(t,
		sameID("data.multica_mcp_server.test", "multica_mcp_server.test"),
		statecheck.ExpectKnownValue("data.multica_mcp_server.test", tfjsonpath.New("transport"), knownvalue.StringExact("http")),
	)
}
