//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"slices"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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
	attached := testlib.NewSnapshot[skillLabels]("attached")
	detached := testlib.NewSnapshot[skillLabels]("detached")
	steps := []resource.TestStep{
		{
			Config:            skillLabelConfig,
			ConfigStateChecks: []statecheck.StateCheck{attached.RecordFunc(readSkillLabels(cli))},
		},
		{
			// Removing only the attachment detaches the label from the skill.
			Config:            skillLabelParents,
			ConfigStateChecks: []statecheck.StateCheck{detached.RecordFunc(readSkillLabels(cli))},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the detached step already checks that removing
	// the attachment detaches the label, and destroy deletes the skill with it.
	attached.Check(t, expectSkillLabel(true))
	detached.Check(t, expectSkillLabel(false))
}

// skillLabels is multica_label.test and the labels the CLI lists on
// multica_skill.test.
type skillLabels struct {
	labelID string
	labels  []multicacli.Label
}

// readSkillLabels reads, through the CLI, the labels on multica_skill.test.
func readSkillLabels(cli *multicacli.CLI) func(context.Context, *tfjson.State) (skillLabels, error) {
	return func(ctx context.Context, state *tfjson.State) (skillLabels, error) {
		skillID, err := multicatest.StateID(state, "multica_skill.test")
		if err != nil {
			return skillLabels{}, err
		}
		labelID, err := multicatest.StateID(state, "multica_label.test")
		if err != nil {
			return skillLabels{}, err
		}
		labels, err := cli.SkillLabelList(ctx, skillID)
		return skillLabels{labelID: labelID, labels: labels}, err
	}
}

// expectSkillLabel expects multica_label.test on the skill exactly when
// want is true.
func expectSkillLabel(want bool) func(skillLabels) []testlib.Field {
	return func(got skillLabels) []testlib.Field {
		attached := slices.ContainsFunc(got.labels, func(label multicacli.Label) bool { return label.ID == got.labelID })
		return []testlib.Field{{Name: "label " + got.labelID + " attached", Got: fmt.Sprint(attached), Want: fmt.Sprint(want)}}
	}
}
