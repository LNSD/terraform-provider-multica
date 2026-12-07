package resources_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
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
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("status"), knownvalue.StringExact("paused")),
				statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("execution_mode"), knownvalue.StringExact("run_only")),
			},
		},
		{
			ResourceName:      "multica_autopilot.test",
			ImportState:       true,
			ImportStateVerify: true,
		},
		{
			ResourceName:    "multica_autopilot.test",
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
		},
		{
			// Removing the optional attributes clears them on the server.
			Config: autopilotConfig(runtimeID, title, ""),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("status"), knownvalue.StringExact("active")),
				statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("description"), knownvalue.Null()),
				statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("issue_title_template"), knownvalue.Null()),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the API archives an autopilot and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}
