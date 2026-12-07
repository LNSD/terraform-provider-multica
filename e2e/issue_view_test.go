//go:build e2e

package e2e

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
)

func issueViewConfig(name, scopeVariant, status string) string {
	return fmt.Sprintf(`
resource "multica_issue_view" "test" {
  name          = %q
  scope_type    = "workspace"
  scope_variant = %s
  query         = jsonencode({ statusFilters = [%q] })
}
`, name, scopeVariant, status)
}

// expectIssueView lists the view fields issueViewConfig sets. variant is ""
// for none.
func expectIssueView(name, variant, status string) func(multicacli.IssueView) []testlib.Field {
	return func(view multicacli.IssueView) []testlib.Field {
		gotVariant := ""
		if view.ScopeVariant != nil {
			gotVariant = *view.ScopeVariant
		}
		return []testlib.Field{
			{Name: "name", Got: view.Name, Want: name},
			{Name: "scope_type", Got: view.ScopeType, Want: "workspace"},
			{Name: "scope_variant", Got: gotVariant, Want: variant},
			{Name: "visibility", Got: view.Visibility, Want: "workspace"},
			{Name: "query", Got: fmt.Sprint(view.Query["statusFilters"]), Want: fmt.Sprintf("[%s]", status)},
		}
	}
}

func TestIssueView_CreateUpdateDestroy_ServerMatchesConfig(t *testing.T) {
	//* Given
	cli := newCLI(t)
	steps := []resource.TestStep{
		{
			Config: issueViewConfig("e2e-view", `"agents"`, "todo"),
			Check:  testlib.CheckServerState("multica_issue_view.test", cli.IssueViewGet, expectIssueView("e2e-view", "agents", "todo")),
		},
		{
			Config: issueViewConfig("e2e-view-renamed", "null", "done"),
			// An update in place, not a replacement, so the provider's
			// Update is what changed the server.
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_issue_view.test", plancheck.ResourceActionUpdate),
				},
			},
			Check: testlib.CheckServerState("multica_issue_view.test", cli.IssueViewGet, expectIssueView("e2e-view-renamed", "", "done")),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
		CheckDestroy:             testlib.CheckDestroyed("multica_issue_view", cli.IssueViewGet),
	})

	//* Then
	// resource.Test has run every step's Check and CheckDestroy, and failed t
	// on a mismatch.
}
