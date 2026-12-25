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

func TestAccQuickAction_LookupByName_FindsTheAction(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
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
`, multicatest.Name("qa"), runtimeID)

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
		sameID("data.multica_quick_action.test", "multica_quick_action.test"),
		statecheck.ExpectKnownValue("data.multica_quick_action.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
		statecheck.ExpectKnownValue("data.multica_quick_action.test", tfjsonpath.New("status"), knownvalue.StringExact("active")),
	)
}
