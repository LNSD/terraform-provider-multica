package datasources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccProperty_LookupByName_FindsTheProperty(t *testing.T) {
	//* Given
	// Property names are at most 32 characters.
	name := testName("property")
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

	checks := []statecheck.StateCheck{
		sameID("data.multica_property.test", "multica_property.test"),
		statecheck.ExpectKnownValue("data.multica_property.test", tfjsonpath.New("type"), knownvalue.StringExact("text")),
	}

	//* When
	applyAndCheck(t, config, checks)

	//* Then
	// applyAndCheck has failed t unless every check held.
}
