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
	final := multicatest.NewState("updated")
	updating := multicatest.NewPlan("updating")
	created := testlib.NewSnapshot[multicacli.IssueView]("created")
	updated := testlib.NewSnapshot[multicacli.IssueView]("updated")
	steps := []resource.TestStep{
		{
			Config:            issueViewConfig("e2e-view", `"agents"`, "todo"),
			ConfigStateChecks: []statecheck.StateCheck{created.Record("multica_issue_view.test", cli.IssueViewGet)},
		},
		{
			Config:            issueViewConfig("e2e-view-renamed", "null", "done"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{updating.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{updated.Record("multica_issue_view.test", cli.IssueViewGet), final.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t, expectIssueView("e2e-view", "agents", "todo"))
	updating.Check(t, expectUpdateInPlace("multica_issue_view.test")...)
	updated.Check(t, expectIssueView("e2e-view-renamed", "", "done"))
	testlib.AssertDestroyed(t, final, "multica_issue_view", cli.IssueViewGet)
}
