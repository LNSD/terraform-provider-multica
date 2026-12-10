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

func TestAccProject_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	title := testName("project")
	created := multicatest.NewState("created")
	unset := multicatest.NewState("unset")
	cleared := multicatest.NewState("cleared")
	steps := []resource.TestStep{
		{
			Config: fmt.Sprintf(`
resource "multica_project" "test" {
  title       = %q
  description = "terraform acceptance test"
  icon        = "🧪"
  status      = "in_progress"
  priority    = "high"
  start_date  = "2026-12-01"
  due_date    = "2027-01-31"
}
`, title),
			ConfigStateChecks: []statecheck.StateCheck{created.Record()},
		},
		{
			// Removing the optional attributes leaves them unmanaged: the
			// server keeps them.
			Config: fmt.Sprintf(`
resource "multica_project" "test" {
  title = %q
}
`, title+"-renamed"),
			ConfigStateChecks: []statecheck.StateCheck{unset.Record()},
		},
		{
			// "" clears a text or a date.
			Config: fmt.Sprintf(`
resource "multica_project" "test" {
  title       = %q
  description = ""
  icon        = ""
  start_date  = ""
  due_date    = ""
}
`, title+"-renamed"),
			ConfigStateChecks: []statecheck.StateCheck{cleared.Record()},
		},
		{ResourceName: "multica_project.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_project.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t,
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("status"), knownvalue.StringExact("in_progress")),
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("due_date"), knownvalue.StringExact("2027-01-31")),
	)
	unset.Check(t,
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("title"), knownvalue.StringExact(title+"-renamed")),
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("status"), knownvalue.StringExact("in_progress")),
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("description"), knownvalue.StringExact("terraform acceptance test")),
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("due_date"), knownvalue.StringExact("2027-01-31")),
	)
	cleared.Check(t,
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("description"), knownvalue.StringExact("")),
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("icon"), knownvalue.StringExact("")),
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("start_date"), knownvalue.StringExact("")),
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("due_date"), knownvalue.StringExact("")),
	)
	assertDestroyed(t, cleared, "multica_project", getProject)
}

func TestAccProject_RemovedBlock_RefusesDestroy(t *testing.T) {
	//* Given
	title := testName("protected")
	config := func(protected bool) string {
		return fmt.Sprintf(`
resource "multica_project" "test" {
  title               = %q
  deletion_protection = %t
}
`, title, protected)
	}
	var failed multicatest.Errors
	unprotected := multicatest.NewState("unprotected")
	steps := []resource.TestStep{
		{Config: config(true)},
		{
			// Removing the block, as a refactor without a moved block does,
			// plans a destroy that deletion_protection refuses.
			Config: `# multica_project.test removed`,
		},
		{Config: config(false), ConfigStateChecks: []statecheck.StateCheck{unprotected.Record()}},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`Deletion protection is enabled`))
	assertDestroyed(t, unprotected, "multica_project", getProject)
}

// getProject is the lookup assertDestroyed runs for multica_project.
func getProject(ctx context.Context, c *client.Client, id string) error {
	_, err := c.Projects.Get(ctx, client.ProjectID(id))
	return err
}

func TestAccProject_Query_FindsProject(t *testing.T) {
	//* Given
	title := testName("project-query")
	var id string
	created := multicatest.NewState("created")
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: fmt.Sprintf(`
resource "multica_project" "test" {
  title = %q
}
`, title),
			ConfigStateChecks: []statecheck.StateCheck{
				created.Record(),
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryStep("multica_project", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t, expectFinds("multica_project", idOf(&id))...)
	assertDestroyed(t, created, "multica_project", getProject)
}

func TestAccProject_Private_NeverPlansToRemoveTokenUser(t *testing.T) {
	//* Given
	email := requireMemberEmail(t)
	title := testName("project-private")
	private := multicatest.NewState("private")
	listed := multicatest.NewState("listed")
	unlisted := multicatest.NewState("unlisted")
	shared := multicatest.NewState("shared")
	config := func(lines string) string {
		return fmt.Sprintf(`
data "multica_workspace_member" "owner" {
  email = %q
}

resource "multica_project" "test" {
  title = %q
  %s
}
`, email, title, lines)
	}
	steps := []resource.TestStep{
		{
			// The token's user is a member without being listed.
			Config: config(`
  visibility = "private"
  member_ids = []`),
			ConfigStateChecks: []statecheck.StateCheck{private.Record()},
		},
		{
			Config: config(`
  visibility = "private"
  member_ids = [data.multica_workspace_member.owner.user_id]`),
			ConfigStateChecks: []statecheck.StateCheck{listed.Record()},
		},
		{
			// Unlisting the token's user keeps it a member, and the plan
			// converges.
			Config: config(`
  visibility = "private"
  member_ids = []`),
			ConfigStateChecks: []statecheck.StateCheck{unlisted.Record()},
		},
		{
			Config:            config(`visibility = "workspace"`),
			ConfigStateChecks: []statecheck.StateCheck{shared.Record()},
		},
		{ResourceName: "multica_project.test", ImportState: true, ImportStateVerify: true},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	private.Check(t,
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("member_ids"), knownvalue.SetSizeExact(0)),
	)
	listed.Check(t, statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("member_ids"), knownvalue.SetSizeExact(1)))
	unlisted.Check(t, statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("member_ids"), knownvalue.SetSizeExact(0)))
	shared.Check(t, statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("visibility"), knownvalue.StringExact("workspace")))
	assertDestroyed(t, shared, "multica_project", getProject)
}

func TestAccProject_MembersOnWorkspaceProject_FailsPlan(t *testing.T) {
	//* Given
	var failed multicatest.Errors
	steps := []resource.TestStep{{Config: `
resource "multica_project" "test" {
  title      = "never created"
  member_ids = []
}
`}}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the plan fails, so the test creates nothing.
	failed.Match(t, regexp.MustCompile(`Project members need a private project`))
}
