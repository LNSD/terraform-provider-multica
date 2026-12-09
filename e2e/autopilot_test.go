//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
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
  title       = %q
  assignee_id = multica_agent.test.id
}
`, os.Getenv(e2eRuntimeEnv), title)
}

// editAutopilotInMultica changes, through the CLI, the attributes the
// configuration leaves unset, as a user would in the UI: it pauses the
// autopilot.
func editAutopilotInMultica(cli *multicacli.CLI) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		id, err := testlib.ResourceID(state, "multica_autopilot.test")
		if err != nil {
			return err
		}
		projectID, err := testlib.ResourceID(state, "multica_project.test")
		if err != nil {
			return err
		}
		return cli.AutopilotUpdate(context.Background(), id,
			"--description", "set in the UI",
			"--project", projectID,
			"--status", "paused",
			"--mode", "run_only",
			"--issue-title-template", "UI {{date}}",
		)
	}
}

// checkAutopilotEditsKept checks that the server keeps what
// editAutopilotInMultica set.
func checkAutopilotEditsKept(cli *multicacli.CLI) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		projectID, err := testlib.ResourceID(state, "multica_project.test")
		if err != nil {
			return err
		}
		expect := func(autopilot multicacli.Autopilot) []testlib.Field {
			return []testlib.Field{
				{Name: "title", Got: autopilot.Title, Want: "e2e-autopilot-renamed"},
				{Name: "description", Got: testlib.Optional(autopilot.Description), Want: "set in the UI"},
				{Name: "project_id", Got: testlib.Optional(autopilot.ProjectID), Want: projectID},
				{Name: "status", Got: autopilot.Status, Want: "paused"},
				{Name: "execution_mode", Got: autopilot.ExecutionMode, Want: "run_only"},
				{Name: "issue_title_template", Got: testlib.Optional(autopilot.IssueTitleTemplate), Want: "UI {{date}}"},
			}
		}
		return testlib.CheckServerState("multica_autopilot.test", cli.AutopilotGet, expect)(state)
	}
}

func TestAutopilot_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	steps := []resource.TestStep{
		{
			Config: autopilotTitleOnlyConfig("e2e-autopilot"),
			Check:  editAutopilotInMultica(cli),
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			Config:           autopilotTitleOnlyConfig("e2e-autopilot-renamed"),
			ConfigPlanChecks: expectUpdateInPlace("multica_autopilot.test"),
			Check:            checkAutopilotEditsKept(cli),
		},
	}

	//* When
	// No CheckDestroy: the CLI still reads a deleted autopilot.
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch.
}
