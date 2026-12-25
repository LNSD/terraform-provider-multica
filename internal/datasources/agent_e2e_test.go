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

func TestAccAgent_LookupByName_FindsTheAgent(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	config := fmt.Sprintf(`
resource "multica_agent" "test" {
  name        = %q
  description = "terraform acceptance test"
  runtime_id  = %q
}

data "multica_agent" "test" {
  name       = multica_agent.test.name
  depends_on = [multica_agent.test]
}
`, multicatest.Name("agent"), runtimeID)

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
		sameID("data.multica_agent.test", "multica_agent.test"),
		statecheck.ExpectKnownValue("data.multica_agent.test", tfjsonpath.New("description"), knownvalue.StringExact("terraform acceptance test")),
		statecheck.ExpectKnownValue("data.multica_agent.test", tfjsonpath.New("runtime_id"), knownvalue.StringExact(runtimeID)),
	)
}
