package resources_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// issueViewConfig is a project view. query lists its keys out of the order
// the server stores them in, so a second plan is empty only when the
// provider compares the documents by value.
func issueViewConfig(name, scopeVariant, query string) string {
	return fmt.Sprintf(`
resource "multica_project" "test" {
  title = %[1]q
}

resource "multica_issue_view" "test" {
  name          = %[1]q
  scope_type    = "project"
  scope_id      = multica_project.test.id
  scope_variant = %[2]s
  query         = %[3]s
  display       = jsonencode({ viewMode = "board" })
}
`, name, scopeVariant, query)
}

func TestAccIssueView_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	name := multicatest.Name("view")
	created := multicatest.NewState("created")
	updated := multicatest.NewState("updated")
	steps := []resource.TestStep{
		{
			Config:            issueViewConfig(name, `"agents"`, `jsonencode({ statusFilters = ["todo"], includeNoAssignee = true })`),
			ConfigStateChecks: []statecheck.StateCheck{created.Record()},
		},
		{
			// Clearing scope_variant and changing the query is an update in
			// place that names the revision it was planned against.
			Config:            issueViewConfig(name+"-2", "null", `jsonencode({ statusFilters = ["todo", "in_progress"], includeNoAssignee = true })`),
			ConfigStateChecks: []statecheck.StateCheck{updated.Record()},
		},
		{ResourceName: "multica_issue_view.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_issue_view.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t,
		statecheck.ExpectKnownValue("multica_issue_view.test", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("multica_issue_view.test", tfjsonpath.New("visibility"), knownvalue.StringExact("workspace")),
		statecheck.ExpectKnownValue("multica_issue_view.test", tfjsonpath.New("definition_version"), knownvalue.Int64Exact(1)),
		statecheck.ExpectKnownValue("multica_issue_view.test", tfjsonpath.New("scope_variant"), knownvalue.StringExact("agents")),
		statecheck.ExpectKnownValue("multica_issue_view.test", tfjsonpath.New("revision"), knownvalue.Int64Exact(1)),
	)
	updated.Check(t,
		statecheck.ExpectKnownValue("multica_issue_view.test", tfjsonpath.New("name"), knownvalue.StringExact(name+"-2")),
		statecheck.ExpectKnownValue("multica_issue_view.test", tfjsonpath.New("scope_variant"), knownvalue.Null()),
		statecheck.ExpectKnownValue("multica_issue_view.test", tfjsonpath.New("revision"), knownvalue.Int64Exact(2)),
	)
	assertSameID(t, "multica_issue_view.test", created, updated)
	assertDestroyed(t, updated, "multica_issue_view", getIssueView)
}

func TestAccIssueView_DeletedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	name := multicatest.Name("view-deleted")
	vanished := newRecreation("multica_issue_view.test")
	steps := vanished.steps(t, issueViewConfig(name, "null", `jsonencode({ statusFilters = ["todo"] })`),
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.IssueViews.Delete(ctx, client.IssueViewID(attribute("id")))
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	vanished.assertRecreated(t)
	assertDestroyed(t, vanished.recreated, "multica_issue_view", getIssueView)
}

// getIssueView is the lookup assertDestroyed runs for multica_issue_view.
func getIssueView(ctx context.Context, c *client.Client, id string) error {
	_, err := c.IssueViews.Get(ctx, client.IssueViewID(id))
	return err
}

func TestAccIssueView_ScopeIDOnWorkspaceView_FailsPlan(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	// Multica would drop the scope_id of a workspace view.
	config := `
resource "multica_issue_view" "test" {
  name       = "unused scope"
  scope_type = "workspace"
  scope_id   = "00000000-0000-0000-0000-000000000000"
  query      = jsonencode({})
}
`

	var failed multicatest.Errors
	steps := []resource.TestStep{
		{Config: config, PlanOnly: true},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the plan fails, so the test creates nothing.
	failed.Match(t, regexp.MustCompile("Unused scope_id"))
}

func TestAccIssueView_Query_FindsView(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	name := multicatest.Name("view-query")
	var id string
	created := multicatest.NewState("created")
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: issueViewConfig(name, "null", `jsonencode({})`),
			ConfigStateChecks: []statecheck.StateCheck{
				created.Record(),
				statecheck.ExpectKnownValue("multica_issue_view.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryStep("multica_issue_view", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t, expectFinds("multica_issue_view", idOf(&id))...)
	assertDestroyed(t, created, "multica_issue_view", getIssueView)
}
