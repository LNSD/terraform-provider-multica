//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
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
// configuration leaves unset, as a user would in the UI.
func editSkillInMultica(cli *multicacli.CLI) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		id, err := testlib.ResourceID(state, "multica_skill.test")
		if err != nil {
			return err
		}
		return cli.SkillUpdate(context.Background(), id, "--description", "set in the UI")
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
	steps := []resource.TestStep{
		{
			Config: skillNameOnlyConfig("e2e-unmanaged-skill"),
			Check:  editSkillInMultica(cli),
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			Config:           skillNameOnlyConfig("e2e-unmanaged-skill-renamed"),
			ConfigPlanChecks: expectUpdateInPlace("multica_skill.test"),
			Check:            testlib.CheckServerState("multica_skill.test", cli.SkillGet, expectSkillEditsKept),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
		CheckDestroy:             testlib.CheckDestroyed("multica_skill", cli.SkillGet),
	})

	//* Then
	// resource.Test has run every step's Check and CheckDestroy, and failed t
	// on a mismatch.
}
