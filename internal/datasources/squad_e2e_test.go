package datasources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccSquad_LookupByName_FindsTheSquad(t *testing.T) {
	//* Given
	config := fmt.Sprintf(`
resource "multica_agent" "leader" {
  name       = "%[1]s-leader"
  runtime_id = %[2]q
}

resource "multica_squad" "test" {
  name      = %[1]q
  leader_id = multica_agent.leader.id
}

data "multica_squad" "test" {
  name       = multica_squad.test.name
  depends_on = [multica_squad.test]
}
`, testName("squad"), requireRuntimeID(t))

	checks := []statecheck.StateCheck{
		sameID("data.multica_squad.test", "multica_squad.test"),
		statecheck.CompareValuePairs("data.multica_squad.test", tfjsonpath.New("leader_id"), "multica_agent.leader", tfjsonpath.New("id"), compare.ValuesSame()),
	}

	//* When
	applyAndCheck(t, config, checks)

	//* Then
	// applyAndCheck has failed t unless every check held.
}
