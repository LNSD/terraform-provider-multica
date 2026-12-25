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

// quickActionConfig is a public quick action calling an agent every member
// may invoke. The prompt is a heredoc; Multica stores it without the final
// newline.
func quickActionConfig(name, status string) string {
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name               = "e2e-quick-action-agent"
  runtime_id         = %q
  invocation_targets = [{ type = "workspace" }]
}

resource "multica_quick_action" "test" {
  name          = %q
  assignee_type = "agent"
  assignee_id   = multica_agent.test.id
  status        = %q
  prompt        = <<-EOT
    Review this issue.
  EOT
}
`, os.Getenv(e2eRuntimeEnv), name, status)
}

func expectQuickAction(name, status string) func(multicacli.QuickAction) []testlib.Field {
	return func(action multicacli.QuickAction) []testlib.Field {
		return []testlib.Field{
			{Name: "name", Got: action.Name, Want: name},
			{Name: "assignee_type", Got: action.AssigneeType, Want: "agent"},
			{Name: "prompt", Got: action.Prompt, Want: "Review this issue."},
			{Name: "visibility", Got: action.Visibility, Want: "public"},
			{Name: "status", Got: action.Status, Want: status},
		}
	}
}

func TestQuickAction_CreateUpdateDestroy_ServerMatchesConfig(t *testing.T) {
	//* Given
	cli := newCLI(t)
	final := multicatest.NewState("updated")
	updating := multicatest.NewPlan("updating")
	created := testlib.NewSnapshot[multicacli.QuickAction]("created")
	updated := testlib.NewSnapshot[multicacli.QuickAction]("updated")
	steps := []resource.TestStep{
		{
			Config:            quickActionConfig("e2e-qa", "active"),
			ConfigStateChecks: []statecheck.StateCheck{created.Record("multica_quick_action.test", cli.QuickActionGet)},
		},
		{
			Config:            quickActionConfig("e2e-qa-renamed", "archived"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{updating.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{updated.Record("multica_quick_action.test", cli.QuickActionGet), final.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t, expectQuickAction("e2e-qa", "active"))
	updating.Check(t, expectUpdateInPlace("multica_quick_action.test")...)
	updated.Check(t, expectQuickAction("e2e-qa-renamed", "archived"))
	testlib.AssertDestroyed(t, final, "multica_quick_action", cli.QuickActionGet)
}

// quickActionNameOnlyConfig declares a quick action that leaves description,
// visibility and status unset, so they are unmanaged.
func quickActionNameOnlyConfig(name string) string {
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name               = "e2e-unmanaged-quick-action-agent"
  runtime_id         = %q
  invocation_targets = [{ type = "workspace" }]
}

resource "multica_quick_action" "test" {
  name          = %q
  assignee_type = "agent"
  assignee_id   = multica_agent.test.id
  prompt        = "Review this issue."
}
`, os.Getenv(e2eRuntimeEnv), name)
}

// editQuickActionInMultica describes the quick action *id, makes it private
// and archives it through the CLI, as a user would in the UI.
func editQuickActionInMultica(t *testing.T, cli *multicacli.CLI, id *string) func() {
	t.Helper()
	return func() {
		err := cli.QuickActionUpdate(t.Context(), *id,
			"--description", "set in the UI", "--visibility", "private", "--status", "archived")
		if err != nil {
			t.Fatalf("editing the quick action in Multica: %v", err)
		}
	}
}

// expectQuickActionEditsKept expects the server to keep what
// editQuickActionInMultica set.
func expectQuickActionEditsKept(action multicacli.QuickAction) []testlib.Field {
	return []testlib.Field{
		{Name: "name", Got: action.Name, Want: "e2e-unmanaged-qa-renamed"},
		{Name: "description", Got: action.Description, Want: "set in the UI"},
		{Name: "visibility", Got: action.Visibility, Want: "private"},
		{Name: "status", Got: action.Status, Want: "archived"},
	}
}

func TestQuickAction_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var id string
	final := multicatest.NewState("renamed")
	reapplying := multicatest.NewPlan("reapplying")
	renaming := multicatest.NewPlan("renaming")
	renamed := testlib.NewSnapshot[multicacli.QuickAction]("renamed")
	steps := []resource.TestStep{
		{
			Config:            quickActionNameOnlyConfig("e2e-unmanaged-qa"),
			ConfigStateChecks: []statecheck.StateCheck{testlib.CaptureID("multica_quick_action.test", &id)},
		},
		{
			// The edits are not drift: the attributes are unmanaged.
			PreConfig:        editQuickActionInMultica(t, cli, &id),
			Config:           quickActionNameOnlyConfig("e2e-unmanaged-qa"),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{reapplying.Record()}},
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			Config:            quickActionNameOnlyConfig("e2e-unmanaged-qa-renamed"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{renaming.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{renamed.Record("multica_quick_action.test", cli.QuickActionGet), final.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	reapplying.Check(t, plancheck.ExpectEmptyPlan())
	renaming.Check(t, expectUpdateInPlace("multica_quick_action.test")...)
	renamed.Check(t, expectQuickActionEditsKept)
	testlib.AssertDestroyed(t, final, "multica_quick_action", cli.QuickActionGet)
}
