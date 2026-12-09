//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
)

// skillLabelParents is a skill and a skill label, not attached.
const skillLabelParents = `
resource "multica_skill" "test" {
  name    = "e2e-skill-label"
  content = "# e2e"
}

resource "multica_label" "test" {
  resource_type = "skill"
  name          = "e2e-skill-label"
  color         = "#22c55e"
}
`

// skillLabelConfig attaches the label to the skill.
const skillLabelConfig = skillLabelParents + `
resource "multica_skill_label" "test" {
  skill_id = multica_skill.test.id
  label_id = multica_label.test.id
}
`

func TestSkillLabel_AttachDetach_ServerMatchesConfig(t *testing.T) {
	//* Given
	cli := newCLI(t)
	steps := []resource.TestStep{
		{
			Config: skillLabelConfig,
			Check:  checkSkillLabel(cli, true),
		},
		{
			// Removing only the attachment detaches the label from the skill.
			Config: skillLabelParents,
			Check:  checkSkillLabel(cli, false),
		},
	}

	//* When
	// No CheckDestroy: the last step already checks that removing the
	// attachment detaches the label, and destroy deletes the skill with it.
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch.
}

// checkSkillLabel returns a check that polls until the CLI lists
// multica_label.test on multica_skill.test exactly when want is true.
func checkSkillLabel(cli *multicacli.CLI, want bool) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		skillID, err := testlib.ResourceID(state, "multica_skill.test")
		if err != nil {
			return err
		}
		labelID, err := testlib.ResourceID(state, "multica_label.test")
		if err != nil {
			return err
		}
		return testlib.Eventually(func(ctx context.Context) error {
			labels, err := cli.SkillLabelList(ctx, skillID)
			if err != nil {
				return err
			}
			attached := slices.ContainsFunc(labels, func(label multicacli.Label) bool { return label.ID == labelID })
			if attached != want {
				return fmt.Errorf("label %s on skill %s: attached = %t, want %t", labelID, skillID, attached, want)
			}
			return nil
		})
	}
}
