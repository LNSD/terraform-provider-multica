package resources_test

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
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
	name := testName("view")
	created := multicatest.NewState("created")
	updating := multicatest.NewPlan("updating")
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
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{updating.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{updated.Record()},
		},
		{ResourceName: "multica_issue_view.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_issue_view.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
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
	updating.Check(t, plancheck.ExpectResourceAction("multica_issue_view.test", plancheck.ResourceActionUpdate))
	updated.Check(t,
		statecheck.ExpectKnownValue("multica_issue_view.test", tfjsonpath.New("name"), knownvalue.StringExact(name+"-2")),
		statecheck.ExpectKnownValue("multica_issue_view.test", tfjsonpath.New("scope_variant"), knownvalue.Null()),
		statecheck.ExpectKnownValue("multica_issue_view.test", tfjsonpath.New("revision"), knownvalue.Int64Exact(2)),
	)
	assertDestroyed(t, updated, "multica_issue_view", getIssueView)
}

func TestAccIssueView_DeletedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := testName("view-deleted")
	vanished := newRecreation("multica_issue_view.test")
	steps := vanished.steps(t, issueViewConfig(name, "null", `jsonencode({ statusFilters = ["todo"] })`),
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.IssueViews.Delete(ctx, client.IssueViewID(attribute("id")))
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	vanished.assertRecreated(t)
	assertDestroyed(t, vanished.recreated, "multica_issue_view", getIssueView)
}

// unmanagedIssueViewConfig is a workspace view that leaves visibility and
// display unset.
func unmanagedIssueViewConfig(name string) string {
	return fmt.Sprintf(`
resource "multica_issue_view" "test" {
  name       = %q
  scope_type = "workspace"
  query      = jsonencode({})
}
`, name)
}

func TestAccIssueView_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	name := testName("view-ui")
	var viewID string
	// editInMultica makes the view private and saves a layout, as a user
	// would in the app.
	editInMultica := func() {
		multicaClient := requireAcceptanceClient(t)
		id := client.IssueViewID(viewID)
		view, err := multicaClient.IssueViews.Get(t.Context(), id)
		if err != nil {
			t.Fatalf("IssueViews.Get() error = %v", err)
		}
		_, err = multicaClient.IssueViews.Update(t.Context(), id, client.UpdateIssueViewRequest{
			Visibility:        new(client.IssueViewPrivate),
			Display:           json.RawMessage(`{"viewMode":"board"}`),
			ExpectedRevision:  view.Revision,
			DefinitionVersion: &view.DefinitionVersion,
		})
		if err != nil {
			t.Fatalf("IssueViews.Update() error = %v", err)
		}
	}
	created := multicatest.NewState("created")
	editedOutside := multicatest.NewPlan("edited outside")
	renaming := multicatest.NewPlan("renaming")
	renamed := multicatest.NewState("renamed")
	steps := []resource.TestStep{
		{
			Config: unmanagedIssueViewConfig(name),
			ConfigStateChecks: []statecheck.StateCheck{
				created.Record(),
				statecheck.ExpectKnownValue("multica_issue_view.test", tfjsonpath.New("id"), captureString{&viewID}),
			},
		},
		{
			PreConfig:        editInMultica,
			Config:           unmanagedIssueViewConfig(name),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{editedOutside.Record()}},
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			Config:            unmanagedIssueViewConfig(name + "-renamed"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{renaming.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{renamed.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t,
		statecheck.ExpectKnownValue("multica_issue_view.test", tfjsonpath.New("visibility"), knownvalue.StringExact("workspace")),
		statecheck.ExpectKnownValue("multica_issue_view.test", tfjsonpath.New("display"), knownvalue.StringExact("{}")),
	)
	editedOutside.Check(t, plancheck.ExpectEmptyPlan())
	renaming.Check(t, plancheck.ExpectResourceAction("multica_issue_view.test", plancheck.ResourceActionUpdate))
	renamed.Check(t,
		statecheck.ExpectKnownValue("multica_issue_view.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
		statecheck.ExpectKnownValue("multica_issue_view.test", tfjsonpath.New("display"), knownvalue.StringExact(`{"viewMode":"board"}`)),
	)
	assertDestroyed(t, renamed, "multica_issue_view", getIssueView)
}

// getIssueView is the lookup assertDestroyed runs for multica_issue_view.
func getIssueView(ctx context.Context, c *client.Client, id string) error {
	_, err := c.IssueViews.Get(ctx, client.IssueViewID(id))
	return err
}

func TestAccIssueView_ScopeIDOnWorkspaceView_FailsThePlan(t *testing.T) {
	//* Given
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
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile("Unused scope_id"))
	// No destroy assertion: the plan fails, so the test creates nothing.
}

func TestAccIssueView_Query_FindsView(t *testing.T) {
	//* Given
	name := testName("view-query")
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
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t, expectFinds("multica_issue_view", idOf(&id))...)
	assertDestroyed(t, created, "multica_issue_view", getIssueView)
}
