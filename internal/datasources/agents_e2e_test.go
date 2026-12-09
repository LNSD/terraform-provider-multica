package datasources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccAgents_RuntimeFilter_ListsTheAgent(t *testing.T) {
	//* Given
	config := fmt.Sprintf(`
resource "multica_agent" "test" {
  name       = %q
  runtime_id = %q
}

data "multica_agents" "on_runtime" {
  runtime_id = multica_agent.test.runtime_id
  depends_on = [multica_agent.test]
}

data "multica_agents" "other_runtime" {
  runtime_id = "00000000-0000-0000-0000-000000000000"
  depends_on = [multica_agent.test]
}

output "listed" {
  value = contains(data.multica_agents.on_runtime.agents[*].id, multica_agent.test.id)
}
`, testName("agents"), requireRuntimeID(t))

	checks := []statecheck.StateCheck{
		statecheck.ExpectKnownOutputValue("listed", knownvalue.Bool(true)),
		statecheck.ExpectKnownValue("data.multica_agents.other_runtime", tfjsonpath.New("agents"), knownvalue.ListSizeExact(0)),
	}

	//* When
	applyAndCheck(t, config, checks)

	//* Then
	// applyAndCheck has failed t unless every check held.
}
