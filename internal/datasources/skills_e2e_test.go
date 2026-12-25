package datasources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestAccSkills_NoFilter_ListsTheSkill(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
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
`, multicatest.Name("skills"))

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
	)
}
