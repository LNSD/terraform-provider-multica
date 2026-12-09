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
// configuration leaves unset, as a user would in the UI.
func editIssueStatusInMultica(cli *multicacli.CLI) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		id, err := testlib.ResourceID(state, "multica_issue_status.test")
		if err != nil {
			return err
		}
		return cli.IssueStatusUpdate(context.Background(), id,
			"--description", "set in the UI",
			"--color", "#ef4444",
			"--icon", "half",
		)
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
	steps := []resource.TestStep{
		{
			Config: issueStatusNameOnlyConfig("e2e-unmanaged-issue-status"),
			Check:  editIssueStatusInMultica(cli),
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			Config:           issueStatusNameOnlyConfig("e2e-unmanaged-issue-status-renamed"),
			ConfigPlanChecks: expectUpdateInPlace("multica_issue_status.test"),
			Check:            testlib.CheckServerState("multica_issue_status.test", cli.IssueStatusGet, expectIssueStatusEditsKept),
		},
	}

	//* When
	// No CheckDestroy: Multica archives an issue status rather than deleting
	// it.
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch.
}
