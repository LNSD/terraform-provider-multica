package datasources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccMCPServer_LookupByName_FindsTheServer(t *testing.T) {
	//* Given
	config := fmt.Sprintf(`
resource "multica_mcp_server" "test" {
  name   = %q
  config = jsonencode({ url = "https://docs.example.com/mcp" })
}

data "multica_mcp_server" "test" {
  name       = multica_mcp_server.test.name
  depends_on = [multica_mcp_server.test]
}
`, testName("mcp"))

	//* When
	applyAndCheck(t, config,
		//* Then
		sameID("data.multica_mcp_server.test", "multica_mcp_server.test"),
		statecheck.ExpectKnownValue("data.multica_mcp_server.test", tfjsonpath.New("transport"), knownvalue.StringExact("http")),
	)
}
