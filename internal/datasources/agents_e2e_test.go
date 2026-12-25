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

func TestAccAgents_RuntimeFilter_ListsTheAgent(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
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
`, multicatest.Name("agents"), runtimeID)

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
		statecheck.ExpectKnownOutputValue("listed", knownvalue.Bool(true)),
		statecheck.ExpectKnownValue("data.multica_agents.other_runtime", tfjsonpath.New("agents"), knownvalue.ListSizeExact(0)),
	)
}
