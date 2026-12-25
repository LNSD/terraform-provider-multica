//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"os"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// squadMemberConfig adds an agent to a squad and leaves role, the
// membership's only optional attribute, unset.
func squadMemberConfig() string {
	return fmt.Sprintf(`
resource "multica_agent" "leader" {
  name       = "e2e-squad-member-leader"
  runtime_id = %[1]q
}

resource "multica_agent" "test" {
  name       = "e2e-squad-member"
  runtime_id = %[1]q
}

resource "multica_squad" "test" {
  name      = "e2e-squad-member"
  leader_id = multica_agent.leader.id
}

resource "multica_squad_member" "test" {
  squad_id    = multica_squad.test.id
  member_type = "agent"
  member_id   = multica_agent.test.id
}
`, os.Getenv(e2eRuntimeEnv))
}

// setSquadMemberRoleInMultica gives the member a role through the CLI, as a
// user would in the UI.
func setSquadMemberRoleInMultica(t *testing.T, cli *multicacli.CLI, squadID, agentID *string) func() {
	t.Helper()
	return func() {
		if err := cli.SquadMemberSetRole(t.Context(), *squadID, *agentID, "set in the UI"); err != nil {
			t.Fatalf("setting the member's role in Multica: %v", err)
		}
	}
}

func TestSquadMember_RoleSetInMultica_KeptByApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var squadID, agentID string
	reapplying := multicatest.NewPlan("reapplying")
	reapplied := testlib.NewSnapshot[multicacli.SquadMember]("reapplied")
	config := squadMemberConfig()
	steps := []resource.TestStep{
		{
			Config: config,
			ConfigStateChecks: []statecheck.StateCheck{
				testlib.CaptureID("multica_squad.test", &squadID),
				testlib.CaptureID("multica_agent.test", &agentID),
			},
		},
		{
			// The edit is not drift: role is unmanaged.
			PreConfig:        setSquadMemberRoleInMultica(t, cli, &squadID, &agentID),
			Config:           config,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{reapplying.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{
				reapplied.RecordFunc(func(ctx context.Context, _ *tfjson.State) (multicacli.SquadMember, error) {
					return cli.SquadMemberGet(ctx, squadID, agentID)
				}),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: Multica archives a squad and an agent rather than
	// deleting them.
	reapplying.Check(t, plancheck.ExpectEmptyPlan())
	reapplied.Check(t, func(member multicacli.SquadMember) []testlib.Field {
		return []testlib.Field{{Name: "role", Got: member.Role, Want: "set in the UI"}}
	})
}
