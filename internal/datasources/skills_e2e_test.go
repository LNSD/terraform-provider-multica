package datasources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
)

func TestAccSkills_NoFilter_ListsTheSkill(t *testing.T) {
	//* Given
	config := fmt.Sprintf(`
resource "multica_skill" "test" {
  name    = %q
  content = "# Test"
}

data "multica_skills" "all" {
  depends_on = [multica_skill.test]
}

output "listed" {
  value = contains(data.multica_skills.all.skills[*].id, multica_skill.test.id)
}
`, testName("skills"))

	checks := []statecheck.StateCheck{
		statecheck.ExpectKnownOutputValue("listed", knownvalue.Bool(true)),
	}

	//* When
	applyAndCheck(t, config, checks)

	//* Then
	// applyAndCheck has failed t unless every check held.
}
