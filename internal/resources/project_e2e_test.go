package resources_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestAccProject_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	title := multicatest.Name("project")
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
		ProtoV6ProviderFactories: providerFactories,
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
	assertSameID(t, "multica_project.test", created, unset, cleared)
	assertDestroyed(t, cleared, "multica_project", getProject)
}

func TestAccProject_DeletedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	config := fmt.Sprintf(`
resource "multica_project" "test" {
  title = %q
}
`, multicatest.Name("project-deleted"))
	vanished := newRecreation("multica_project.test")
	steps := vanished.steps(t, config,
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.Projects.Delete(ctx, client.ProjectID(attribute("id")))
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	vanished.assertRecreated(t)
	assertDestroyed(t, vanished.recreated, "multica_project", getProject)
}

func projectProtectionConfig(title string, protected bool) string {
	return fmt.Sprintf(`
resource "multica_project" "test" {
  title               = %q
  deletion_protection = %t
}
`, title, protected)
}

func TestAccProject_RemovedBlock_RefusesDestroy(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	title := multicatest.Name("protected")
	var failed multicatest.Errors
	unprotected := multicatest.NewState("unprotected")
	steps := []resource.TestStep{
		{Config: projectProtectionConfig(title, true)},
		{
			// Removing the block, as a refactor without a moved block does,
			// plans a destroy that deletion_protection refuses.
			Config: `# multica_project.test removed`,
		},
		{Config: projectProtectionConfig(title, false), ConfigStateChecks: []statecheck.StateCheck{unprotected.Record()}},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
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
	multicatest.RequireServer(t)
	title := multicatest.Name("project-query")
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
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t, expectFinds("multica_project", idOf(&id))...)
	assertDestroyed(t, created, "multica_project", getProject)
}

// projectWithOwnerConfig is a project with the given lines, next to a lookup
// of the workspace owner.
func projectWithOwnerConfig(email, title, lines string) string {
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

func TestAccProject_Private_NeverPlansToRemoveTokenUser(t *testing.T) {
	//* Given
	email := multicatest.RequireMemberEmail(t)
	title := multicatest.Name("project-private")
	private := multicatest.NewState("private")
	listed := multicatest.NewState("listed")
	unlisted := multicatest.NewState("unlisted")
	shared := multicatest.NewState("shared")
	steps := []resource.TestStep{
		{
			// The token's user is a member without being listed.
			Config: projectWithOwnerConfig(email, title, `
  visibility = "private"
  member_ids = []`),
			ConfigStateChecks: []statecheck.StateCheck{private.Record()},
		},
		{
			Config: projectWithOwnerConfig(email, title, `
  visibility = "private"
  member_ids = [data.multica_workspace_member.owner.user_id]`),
			ConfigStateChecks: []statecheck.StateCheck{listed.Record()},
		},
		{
			// Unlisting the token's user keeps it a member, and the plan
			// converges.
			Config: projectWithOwnerConfig(email, title, `
  visibility = "private"
  member_ids = []`),
			ConfigStateChecks: []statecheck.StateCheck{unlisted.Record()},
		},
		{
			Config:            projectWithOwnerConfig(email, title, `visibility = "workspace"`),
			ConfigStateChecks: []statecheck.StateCheck{shared.Record()},
		},
		{ResourceName: "multica_project.test", ImportState: true, ImportStateVerify: true},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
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
	assertSameID(t, "multica_project.test", private, listed, unlisted, shared)
	assertDestroyed(t, shared, "multica_project", getProject)
}

// leadAgentConfig declares two agents, lead1 and lead2, and a project with
// the given lines.
func leadAgentConfig(runtimeID, title, lines string) string {
	return fmt.Sprintf(`
resource "multica_agent" "lead1" {
  name       = "%[2]s-lead1"
  runtime_id = %[1]q
}

resource "multica_agent" "lead2" {
  name       = "%[2]s-lead2"
  runtime_id = %[1]q
}

resource "multica_project" "test" {
  title = %[2]q
  %[3]s
}
`, runtimeID, title, lines)
}

func TestAccProject_LeadAgentSetChangedRemoved_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	requireLeadAgentSupport(t)
	title := multicatest.Name("project-lead-agent")
	created := multicatest.NewState("created")
	changed := multicatest.NewState("changed")
	paused := multicatest.NewState("paused")
	resumed := multicatest.NewState("resumed")
	removed := multicatest.NewState("removed")
	steps := []resource.TestStep{
		{
			Config: leadAgentConfig(runtimeID, title, `
  lead_agent_id            = multica_agent.lead1.id
  checkin_enabled          = true
  checkin_interval_seconds = 3600`),
			ConfigStateChecks: []statecheck.StateCheck{created.Record()},
		},
		{ResourceName: "multica_project.test", ImportState: true, ImportStateVerify: true},
		{
			Config: leadAgentConfig(runtimeID, title, `
  lead_agent_id            = multica_agent.lead2.id
  checkin_enabled          = true
  checkin_interval_seconds = 3600`),
			ConfigStateChecks: []statecheck.StateCheck{changed.Record()},
		},
		{
			Config: leadAgentConfig(runtimeID, title, `
  lead_agent_id            = multica_agent.lead2.id
  checkin_enabled          = false
  checkin_interval_seconds = 3600`),
			ConfigStateChecks: []statecheck.StateCheck{paused.Record()},
		},
		{
			Config: leadAgentConfig(runtimeID, title, `
  lead_agent_id            = multica_agent.lead2.id
  checkin_enabled          = true
  checkin_interval_seconds = 1800`),
			ConfigStateChecks: []statecheck.StateCheck{resumed.Record()},
		},
		{
			// Removing the Lead Agent turns the unmanaged check-in off.
			Config:            leadAgentConfig(runtimeID, title, `lead_agent_id = ""`),
			ConfigStateChecks: []statecheck.StateCheck{removed.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t,
		statecheck.CompareValuePairs("multica_project.test", tfjsonpath.New("lead_agent_id"), "multica_agent.lead1", tfjsonpath.New("id"), compare.ValuesSame()),
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("checkin_enabled"), knownvalue.Bool(true)),
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("checkin_interval_seconds"), knownvalue.Int64Exact(3600)),
	)
	changed.Check(t,
		statecheck.CompareValuePairs("multica_project.test", tfjsonpath.New("lead_agent_id"), "multica_agent.lead2", tfjsonpath.New("id"), compare.ValuesSame()),
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("checkin_enabled"), knownvalue.Bool(true)),
	)
	paused.Check(t, statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("checkin_enabled"), knownvalue.Bool(false)))
	resumed.Check(t,
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("checkin_enabled"), knownvalue.Bool(true)),
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("checkin_interval_seconds"), knownvalue.Int64Exact(1800)),
	)
	removed.Check(t,
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("lead_agent_id"), knownvalue.StringExact("")),
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("checkin_enabled"), knownvalue.Bool(false)),
		statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("checkin_interval_seconds"), knownvalue.Int64Exact(1800)),
	)
	assertSameID(t, "multica_project.test", created, changed, paused, resumed, removed)
	assertDestroyed(t, removed, "multica_project", getProject)
}

// TestAccProject_LeadAgentOnMinimumServer_FailsPlan runs only against a
// server older than lead_agent_id (the acceptance job's minimum-server run,
// which selects it by MinimumServer in the name): setting it fails the plan,
// and leaving it unset applies with no drift.
func TestAccProject_LeadAgentOnMinimumServer_FailsPlan(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	if multicatest.AcceptanceRun() && serverHasLeadAgent(t) {
		t.Skip("the server has lead_agent_id")
	}
	title := multicatest.Name("project-old")
	var failed multicatest.Errors
	unset := multicatest.NewState("unset")
	steps := []resource.TestStep{
		{Config: leadAgentConfig(runtimeID, title, `lead_agent_id = multica_agent.lead1.id`)},
		{
			Config:            leadAgentConfig(runtimeID, title, ""),
			ConfigStateChecks: []statecheck.StateCheck{unset.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`lead_agent_id needs Multica v0\.17\.1 or later`))
	unset.Check(t, statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("checkin_enabled"), knownvalue.Null()))
	assertDestroyed(t, unset, "multica_project", getProject)
}

func TestAccProject_WorkflowIDOfDefault_FailsPlan(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	var failed multicatest.Errors
	steps := []resource.TestStep{
		{
			Config: fmt.Sprintf(`
resource "multica_project" "test" {
  title       = %q
  workflow_id = %q
}
`, multicatest.Name("project-default-workflow"), defaultIssueWorkflowID(t)),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the plan fails, so the test creates nothing.
	failed.Match(t, regexp.MustCompile(`Default workflow named by its ID`))
}

// projectWorkflowConfig is a workflow and a project whose workflow_id is the
// HCL expression workflowID.
func projectWorkflowConfig(name, workflowID string) string {
	return issueWorkflowConfig(name, "Implement the issue.") + fmt.Sprintf(`
resource "multica_project" "test" {
  title       = %q
  workflow_id = %s
}
`, name, workflowID)
}

func TestAccProject_WorkflowID_SwitchesAndReturnsToDefault(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	name := multicatest.Name("workflow-project")
	onDefault := multicatest.NewState("on default")
	switched := multicatest.NewState("switched")
	returned := multicatest.NewState("returned")
	steps := []resource.TestStep{
		{Config: projectWorkflowConfig(name, `""`), ConfigStateChecks: []statecheck.StateCheck{onDefault.Record()}},
		{Config: projectWorkflowConfig(name, "multica_issue_workflow.test.id"), ConfigStateChecks: []statecheck.StateCheck{switched.Record()}},
		{Config: projectWorkflowConfig(name, `""`), ConfigStateChecks: []statecheck.StateCheck{returned.Record()}},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	onDefault.Check(t, statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("workflow_id"), knownvalue.StringExact("")))
	switched.Check(t, statecheck.CompareValuePairs(
		"multica_project.test", tfjsonpath.New("workflow_id"),
		"multica_issue_workflow.test", tfjsonpath.New("id"),
		compare.ValuesSame(),
	))
	returned.Check(t, statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("workflow_id"), knownvalue.StringExact("")))
	assertSameID(t, "multica_project.test", onDefault, switched, returned)
	assertDestroyed(t, returned, "multica_project", getProject)
	assertDestroyed(t, returned, "multica_issue_workflow", getIssueWorkflow)
}
