package datasources_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestAccSystemWakeup_LookupByRule_ReadsTheDefault(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	config := `
data "multica_system_wakeup" "test" {
  rule = "child_done"
}
`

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
		statecheck.ExpectKnownValue("data.multica_system_wakeup.test", tfjsonpath.New("rule"), knownvalue.StringExact("child_done")),
		statecheck.ExpectKnownValue("data.multica_system_wakeup.test", tfjsonpath.New("builtin_instruction"), knownvalue.NotNull()),
	)
}
