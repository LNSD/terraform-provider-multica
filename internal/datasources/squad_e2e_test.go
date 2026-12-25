package datasources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestAccSquad_LookupByName_FindsTheSquad(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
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
`, multicatest.Name("squad"), runtimeID)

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
		sameID("data.multica_squad.test", "multica_squad.test"),
		statecheck.CompareValuePairs("data.multica_squad.test", tfjsonpath.New("leader_id"), "multica_agent.leader", tfjsonpath.New("id"), compare.ValuesSame()),
	)
}
