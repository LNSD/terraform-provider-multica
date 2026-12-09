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
)

func TestAccProject_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	title := testName("project")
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
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("status"), knownvalue.StringExact("in_progress")),
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("due_date"), knownvalue.StringExact("2027-01-31")),
			},
		},
		{
			// Removing the optional attributes leaves them unmanaged: the
			// server keeps them.
			Config: fmt.Sprintf(`
resource "multica_project" "test" {
  title = %q
}
`, title+"-renamed"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("title"), knownvalue.StringExact(title+"-renamed")),
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("status"), knownvalue.StringExact("in_progress")),
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("description"), knownvalue.StringExact("terraform acceptance test")),
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("due_date"), knownvalue.StringExact("2027-01-31")),
			},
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
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("description"), knownvalue.StringExact("")),
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("icon"), knownvalue.StringExact("")),
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("start_date"), knownvalue.StringExact("")),
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("due_date"), knownvalue.StringExact("")),
			},
		},
		{ResourceName: "multica_project.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_project.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkProjectDestroyed(t),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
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
	steps := []resource.TestStep{
		{Config: config(true)},
		{
			// Removing the block, as a refactor without a moved block does,
			// plans a destroy that deletion_protection refuses.
			Config:      `# multica_project.test removed`,
			ExpectError: regexp.MustCompile(`Deletion protection is enabled`),
		},
		{Config: config(false)},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkProjectDestroyed(t),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has failed t unless the destroy was refused, and the
	// final destroy, with protection off, succeeded.
}

// getProject is the lookup checkDestroyed runs for multica_project.
func getProject(ctx context.Context, c *client.Client, id string) error {
	_, err := c.Projects.Get(ctx, client.ProjectID(id))
	return err
}

// checkProjectDestroyed is the CheckDestroy of every multica_project test.
func checkProjectDestroyed(t *testing.T) resource.TestCheckFunc {
	t.Helper()
	return checkDestroyed(t, "multica_project", getProject)
}

func TestAccProject_Query_FindsProject(t *testing.T) {
	//* Given
	title := testName("project-query")
	var id string
	steps := []resource.TestStep{
		{
			Config: fmt.Sprintf(`
resource "multica_project" "test" {
  title = %q
}
`, title),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryFinds("multica_project", idOf(&id)),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkProjectDestroyed(t),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run the query checks and failed t on a mismatch.
}

func TestAccProject_Private_NeverPlansToRemoveTokenUser(t *testing.T) {
	//* Given
	email := requireMemberEmail(t)
	title := testName("project-private")
	config := func(lines string) string {
		return fmt.Sprintf(`
data "multica_member" "owner" {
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
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("member_ids"), knownvalue.SetSizeExact(0)),
			},
		},
		{
			Config: config(`
  visibility = "private"
  member_ids = [data.multica_member.owner.user_id]`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("member_ids"), knownvalue.SetSizeExact(1)),
			},
		},
		{
			// Unlisting the token's user keeps it a member, and the plan
			// converges.
			Config: config(`
  visibility = "private"
  member_ids = []`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("member_ids"), knownvalue.SetSizeExact(0)),
			},
		},
		{
			Config: config(`visibility = "workspace"`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("visibility"), knownvalue.StringExact("workspace")),
			},
		},
		{ResourceName: "multica_project.test", ImportState: true, ImportStateVerify: true},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkProjectDestroyed(t),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks, and failed t on a
	// mismatch or on a plan that did not converge.
}

func TestAccProject_MembersOnWorkspaceProject_FailsPlan(t *testing.T) {
	//* Given
	steps := []resource.TestStep{
		{
			Config: `
resource "multica_project" "test" {
  title      = "never created"
  member_ids = []
}
`,
			ExpectError: regexp.MustCompile(`Project members need a private project`),
		},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		// No CheckDestroy: the plan fails, so the test creates nothing.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.UnitTest has failed t unless the plan was refused.
}
