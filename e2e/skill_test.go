//go:build e2e

package e2e

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// skillNameOnlyConfig declares a skill that sets only its name and content,
// so its description is unmanaged.
func skillNameOnlyConfig(name string) string {
	return fmt.Sprintf(`
resource "multica_skill" "test" {
  name    = %q
  content = "# e2e"
}
`, name)
}

// editSkillInMultica changes, through the CLI, the description the
// configuration leaves unset on the object *id, as a user would in the UI.
func editSkillInMultica(t *testing.T, cli *multicacli.CLI, id *string) func() {
	t.Helper()
	return func() {
		if err := cli.SkillUpdate(t.Context(), *id, "--description", "set in the UI"); err != nil {
			t.Fatalf("editing multica_skill.test in Multica: %v", err)
		}
	}
}

// expectSkillEditsKept expects the server to keep what editSkillInMultica
// set.
func expectSkillEditsKept(skill multicacli.Skill) []testlib.Field {
	return []testlib.Field{
		{Name: "name", Got: skill.Name, Want: "e2e-unmanaged-skill-renamed"},
		{Name: "description", Got: testlib.Optional(skill.Description), Want: "set in the UI"},
	}
}

func TestSkill_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var id string
	final := multicatest.NewState("renamed")
	renaming := multicatest.NewPlan("renaming")
	renamed := testlib.NewSnapshot[multicacli.Skill]("renamed")
	steps := []resource.TestStep{
		{
			Config:            skillNameOnlyConfig("e2e-unmanaged-skill"),
			ConfigStateChecks: []statecheck.StateCheck{testlib.CaptureID("multica_skill.test", &id)},
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			PreConfig:         editSkillInMultica(t, cli, &id),
			Config:            skillNameOnlyConfig("e2e-unmanaged-skill-renamed"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{renaming.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{renamed.Record("multica_skill.test", cli.SkillGet), final.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	renaming.Check(t, expectUpdateInPlace("multica_skill.test")...)
	renamed.Check(t, expectSkillEditsKept)
	testlib.AssertDestroyed(t, final, "multica_skill", cli.SkillGet)
}
