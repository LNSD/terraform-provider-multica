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

func TestAccProperty_LookupByName_FindsTheProperty(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	// Property names are at most 32 characters.
	name := multicatest.Name("property")
	config := fmt.Sprintf(`
resource "multica_property" "test" {
  name = %q
  type = "text"
}

data "multica_property" "test" {
  name       = upper(multica_property.test.name)
  depends_on = [multica_property.test]
}
`, name)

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
		sameID("data.multica_property.test", "multica_property.test"),
		statecheck.ExpectKnownValue("data.multica_property.test", tfjsonpath.New("type"), knownvalue.StringExact("text")),
	)
}
