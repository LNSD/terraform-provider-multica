package datasources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccSkill_LookupByName_FindsTheSkill(t *testing.T) {
	//* Given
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
`, testName("skill"))

	checks := []statecheck.StateCheck{
		sameID("data.multica_skill.test", "multica_skill.test"),
		statecheck.ExpectKnownValue("data.multica_skill.test", tfjsonpath.New("description"), knownvalue.StringExact("terraform acceptance test")),
	}

	//* When
	applyAndCheck(t, config, checks)

	//* Then
	// applyAndCheck has failed t unless every check held.
}
