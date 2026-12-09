package datasources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccAutopilot_LookupByTitle_FindsTheAutopilot(t *testing.T) {
	//* Given
	config := fmt.Sprintf(`
resource "multica_agent" "worker" {
  name       = "%[1]s-worker"
  runtime_id = %[2]q
}

resource "multica_autopilot" "test" {
  title          = %[1]q
  description    = "terraform acceptance test"
  assignee_type  = "agent"
  assignee_id    = multica_agent.worker.id
  execution_mode = "create_issue"
}

data "multica_autopilot" "test" {
  title      = multica_autopilot.test.title
  depends_on = [multica_autopilot.test]
}
`, testName("autopilot"), requireRuntimeID(t))

	checks := []statecheck.StateCheck{
		sameID("data.multica_autopilot.test", "multica_autopilot.test"),
		statecheck.ExpectKnownValue("data.multica_autopilot.test", tfjsonpath.New("status"), knownvalue.StringExact("active")),
	}

	//* When
	applyAndCheck(t, config, checks)

	//* Then
	// applyAndCheck has failed t unless every check held.
}
