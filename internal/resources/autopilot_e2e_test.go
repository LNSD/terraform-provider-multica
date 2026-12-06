package resources_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func autopilotConfig(runtimeID, title, optional string) string {
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name       = "%[2]s-agent"
  runtime_id = %[1]q
}

resource "multica_autopilot" "test" {
  title       = %[2]q
  assignee_id = multica_agent.test.id
  %[3]s
}
`, runtimeID, title, optional)
}

func TestAccAutopilot_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	title := fmt.Sprintf("tf-acc-autopilot-%d", os.Getpid())
	steps := []resource.TestStep{
		{
			Config: autopilotConfig(runtimeID, title, `
  description          = "terraform acceptance test"
  status               = "paused"
  execution_mode       = "run_only"
  issue_title_template = "Run {{date}}"
`),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("multica_autopilot.test", "id"),
				resource.TestCheckResourceAttr("multica_autopilot.test", "status", "paused"),
				resource.TestCheckResourceAttr("multica_autopilot.test", "execution_mode", "run_only"),
			),
		},
		{
			ResourceName:      "multica_autopilot.test",
			ImportState:       true,
			ImportStateVerify: true,
		},
		{
			// Removing the optional attributes clears them on the server.
			Config: autopilotConfig(runtimeID, title, ""),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("multica_autopilot.test", "status", "active"),
				resource.TestCheckNoResourceAttr("multica_autopilot.test", "description"),
				resource.TestCheckNoResourceAttr("multica_autopilot.test", "issue_title_template"),
			),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch.
}
