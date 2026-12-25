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

func TestAccAutopilot_LookupByTitle_FindsTheAutopilot(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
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
`, multicatest.Name("autopilot"), runtimeID)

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
		sameID("data.multica_autopilot.test", "multica_autopilot.test"),
		statecheck.ExpectKnownValue("data.multica_autopilot.test", tfjsonpath.New("status"), knownvalue.StringExact("active")),
	)
}
