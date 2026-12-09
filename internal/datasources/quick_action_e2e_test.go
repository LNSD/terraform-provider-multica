package datasources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccQuickAction_LookupByName_FindsTheAction(t *testing.T) {
	//* Given
	config := fmt.Sprintf(`
resource "multica_agent" "test" {
  name       = "%[1]s-agent"
  runtime_id = %[2]q
}

resource "multica_quick_action" "test" {
  name          = %[1]q
  assignee_type = "agent"
  assignee_id   = multica_agent.test.id
  visibility    = "private"
  prompt        = "Summarize this issue."
}

data "multica_quick_action" "test" {
  name       = multica_quick_action.test.name
  depends_on = [multica_quick_action.test]
}
`, testName("qa"), requireRuntimeID(t))

	checks := []statecheck.StateCheck{
		sameID("data.multica_quick_action.test", "multica_quick_action.test"),
		statecheck.ExpectKnownValue("data.multica_quick_action.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
		statecheck.ExpectKnownValue("data.multica_quick_action.test", tfjsonpath.New("status"), knownvalue.StringExact("active")),
	}

	//* When
	applyAndCheck(t, config, checks)

	//* Then
	// applyAndCheck has failed t unless every check held.
}
