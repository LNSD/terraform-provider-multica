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

func TestAccSkill_LookupByName_FindsTheSkill(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	config := fmt.Sprintf(`
resource "multica_skill" "test" {
  name        = %q
  description = "terraform acceptance test"
  content     = "# Test"
}

data "multica_skill" "test" {
  name       = multica_skill.test.name
  depends_on = [multica_skill.test]
}
`, multicatest.Name("skill"))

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
		sameID("data.multica_skill.test", "multica_skill.test"),
		statecheck.ExpectKnownValue("data.multica_skill.test", tfjsonpath.New("description"), knownvalue.StringExact("terraform acceptance test")),
	)
}
