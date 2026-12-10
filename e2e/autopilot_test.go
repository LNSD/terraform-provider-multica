//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// autopilotTitleOnlyConfig declares an autopilot that sets only its title
// and assignee, so every other attribute is unmanaged. The project is there
// for editAutopilotInMultica to file the autopilot's issues in.
func autopilotTitleOnlyConfig(title string) string {
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name       = "e2e-autopilot-ui-agent"
  runtime_id = %q
}

resource "multica_project" "test" {
  title = "e2e-autopilot-project"
}

resource "multica_autopilot" "test" {
  title         = %q
  assignee_type = "agent"
  assignee_id   = multica_agent.test.id
}
`, os.Getenv(e2eRuntimeEnv), title)
}

// editAutopilotInMultica changes, through the CLI, the attributes the
// configuration leaves unset on the autopilot *id, as a user would in the
// UI: it pauses the autopilot and files its issues in the project
// *projectID.
func editAutopilotInMultica(t *testing.T, cli *multicacli.CLI, id, projectID *string) func() {
	t.Helper()
	return func() {
		err := cli.AutopilotUpdate(t.Context(), *id,
			"--description", "set in the UI",
			"--project", *projectID,
			"--status", "paused",
			"--mode", "run_only",
			"--issue-title-template", "UI {{date}}",
		)
		if err != nil {
			t.Fatalf("editing the autopilot in Multica: %v", err)
		}
	}
}

// expectAutopilotEditsKept expects the server to keep what
// editAutopilotInMultica set, with the project projectID.
func expectAutopilotEditsKept(projectID string) func(multicacli.Autopilot) []testlib.Field {
	return func(autopilot multicacli.Autopilot) []testlib.Field {
		return []testlib.Field{
			{Name: "title", Got: autopilot.Title, Want: "e2e-autopilot-renamed"},
			{Name: "description", Got: testlib.Optional(autopilot.Description), Want: "set in the UI"},
			{Name: "project_id", Got: testlib.Optional(autopilot.ProjectID), Want: projectID},
			{Name: "status", Got: autopilot.Status, Want: "paused"},
			{Name: "execution_mode", Got: autopilot.ExecutionMode, Want: "run_only"},
			{Name: "issue_title_template", Got: testlib.Optional(autopilot.IssueTitleTemplate), Want: "UI {{date}}"},
		}
	}
}

func TestAutopilot_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var id, projectID string
	renaming := multicatest.NewPlan("renaming")
	renamed := testlib.NewSnapshot[multicacli.Autopilot]("renamed")
	steps := []resource.TestStep{
		{
			Config: autopilotTitleOnlyConfig("e2e-autopilot"),
			ConfigStateChecks: []statecheck.StateCheck{
				testlib.CaptureID("multica_autopilot.test", &id),
				testlib.CaptureID("multica_project.test", &projectID),
			},
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			PreConfig:         editAutopilotInMultica(t, cli, &id, &projectID),
			Config:            autopilotTitleOnlyConfig("e2e-autopilot-renamed"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{renaming.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{renamed.Record("multica_autopilot.test", cli.AutopilotGet)},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the CLI still reads a deleted autopilot.
	renaming.Check(t, expectUpdateInPlace("multica_autopilot.test")...)
	renamed.Check(t, expectAutopilotEditsKept(projectID))
}
