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

// issueStatusNameOnlyConfig declares an issue status that sets only its name
// and category, so its description, color and icon are unmanaged.
func issueStatusNameOnlyConfig(name string) string {
	return fmt.Sprintf(`
resource "multica_issue_status" "test" {
  name     = %q
  category = "started"
}
`, name)
}

// editIssueStatusInMultica changes, through the CLI, the attributes the
// configuration leaves unset on the issue status *id, as a user would in the
// UI.
func editIssueStatusInMultica(t *testing.T, cli *multicacli.CLI, id *string) func() {
	t.Helper()
	return func() {
		err := cli.IssueStatusUpdate(t.Context(), *id,
			"--description", "set in the UI",
			"--color", "#ef4444",
			"--icon", "half",
		)
		if err != nil {
			t.Fatalf("editing the issue status in Multica: %v", err)
		}
	}
}

// expectIssueStatusEditsKept expects the server to keep what
// editIssueStatusInMultica set.
func expectIssueStatusEditsKept(status multicacli.IssueStatus) []testlib.Field {
	return []testlib.Field{
		{Name: "name", Got: status.Name, Want: "e2e-unmanaged-issue-status-renamed"},
		{Name: "description", Got: testlib.Optional(status.Description), Want: "set in the UI"},
		{Name: "color", Got: testlib.Optional(status.Color), Want: "#ef4444"},
		{Name: "icon", Got: testlib.Optional(status.Icon), Want: "half"},
	}
}

func TestIssueStatus_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var id string
	renaming := multicatest.NewPlan("renaming")
	renamed := testlib.NewSnapshot[multicacli.IssueStatus]("renamed")
	steps := []resource.TestStep{
		{
			Config:            issueStatusNameOnlyConfig("e2e-unmanaged-issue-status"),
			ConfigStateChecks: []statecheck.StateCheck{testlib.CaptureID("multica_issue_status.test", &id)},
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			PreConfig:         editIssueStatusInMultica(t, cli, &id),
			Config:            issueStatusNameOnlyConfig("e2e-unmanaged-issue-status-renamed"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{renaming.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{renamed.Record("multica_issue_status.test", cli.IssueStatusGet)},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: Multica archives an issue status rather than
	// deleting it.
	renaming.Check(t, expectUpdateInPlace("multica_issue_status.test")...)
	renamed.Check(t, expectIssueStatusEditsKept)
}
