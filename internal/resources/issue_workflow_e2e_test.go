package resources_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// issueWorkflowConfig declares a workflow named name whose in_progress step
// hands off to the project lead with instructions.
func issueWorkflowConfig(name, instructions string) string {
	return fmt.Sprintf(`
resource "multica_issue_workflow" "test" {
  name = %q
  steps = [
    { status_key = "backlog" },
    { status_key = "todo" },
    {
      status_key      = "in_progress"
      handler         = { type = "project_lead" }
      instructions    = %q
      next_status_key = "in_review"
    },
    { status_key = "in_review", back_status_key = "in_progress" },
    { status_key = "done" },
    { status_key = "cancelled" },
  ]
}
`, name, instructions)
}

func TestAccIssueWorkflow_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := testName("workflow")
	created := multicatest.NewState("created")
	updating := multicatest.NewPlan("updating")
	updated := multicatest.NewState("updated")
	steps := []resource.TestStep{
		{Config: issueWorkflowConfig(name, "Implement the issue."), ConfigStateChecks: []statecheck.StateCheck{created.Record()}},
		{
			Config:            issueWorkflowConfig(name+"-renamed", "Implement and test the issue."),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{updating.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{updated.Record()},
		},
		{ResourceName: "multica_issue_workflow.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_issue_workflow.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t,
		statecheck.ExpectKnownValue("multica_issue_workflow.test", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("multica_issue_workflow.test", tfjsonpath.New("description"), knownvalue.StringExact("")),
		statecheck.ExpectKnownValue("multica_issue_workflow.test", tfjsonpath.New("steps").AtSliceIndex(2).AtMapKey("handler").AtMapKey("type"), knownvalue.StringExact("project_lead")),
	)
	updating.Check(t, plancheck.ExpectResourceAction("multica_issue_workflow.test", plancheck.ResourceActionUpdate))
	updated.Check(t,
		statecheck.ExpectKnownValue("multica_issue_workflow.test", tfjsonpath.New("name"), knownvalue.StringExact(name+"-renamed")),
		statecheck.ExpectKnownValue("multica_issue_workflow.test", tfjsonpath.New("steps").AtSliceIndex(2).AtMapKey("instructions"), knownvalue.StringExact("Implement and test the issue.")),
	)
	assertDestroyed(t, updated, "multica_issue_workflow", getIssueWorkflow)
}

func TestAccIssueWorkflow_DeletedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := testName("workflow-deleted")
	vanished := newRecreation("multica_issue_workflow.test")
	steps := vanished.steps(t, issueWorkflowConfig(name, "Implement the issue."),
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.IssueWorkflows.Delete(ctx, client.IssueWorkflowID(attribute("id")))
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	vanished.assertRecreated(t)
	assertDestroyed(t, vanished.recreated, "multica_issue_workflow", getIssueWorkflow)
}

func TestAccIssueWorkflow_StepsOutOfOrder_FailsPlan(t *testing.T) {
	//* Given
	requireServerEnv(t)
	var failed multicatest.Errors
	steps := []resource.TestStep{
		{
			// Multica would add cancelled and put todo first.
			Config: `
resource "multica_issue_workflow" "test" {
  name = "tf-acc-workflow-order"
  steps = [
    { status_key = "in_progress" },
    { status_key = "todo" },
    { status_key = "done" },
  ]
}
`,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the plan fails, so the test creates nothing.
	failed.Match(t, regexp.MustCompile(`Workflow steps not in Multica's order`))
}

func TestAccIssueWorkflow_ImportDefault_Refuses(t *testing.T) {
	//* Given
	requireServerEnv(t)
	var failed multicatest.Errors
	steps := []resource.TestStep{
		{
			Config: fmt.Sprintf(`
import {
  to = multica_issue_workflow.test
  id = %q
}

resource "multica_issue_workflow" "test" {
  name  = "Imported"
  steps = [{ status_key = "todo" }, { status_key = "done" }, { status_key = "cancelled" }]
}
`, defaultIssueWorkflowID(t)),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the plan fails, so the test creates nothing.
	failed.Match(t, regexp.MustCompile(`Default workflow cannot be managed`))
}

func TestAccProject_WorkflowIDOfDefault_FailsPlan(t *testing.T) {
	//* Given
	requireServerEnv(t)
	var failed multicatest.Errors
	steps := []resource.TestStep{
		{
			Config: fmt.Sprintf(`
resource "multica_project" "test" {
  title       = %q
  workflow_id = %q
}
`, testName("project-default-workflow"), defaultIssueWorkflowID(t)),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the plan fails, so the test creates nothing.
	failed.Match(t, regexp.MustCompile(`Default workflow named by its ID`))
}

func TestAccProject_WorkflowID_SwitchesAndReturnsToDefault(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := testName("workflow-project")
	project := func(workflowID string) string {
		return issueWorkflowConfig(name, "Implement the issue.") + fmt.Sprintf(`
resource "multica_project" "test" {
  title       = %q
  workflow_id = %s
}
`, name, workflowID)
	}
	onDefault := multicatest.NewState("on default")
	switched := multicatest.NewState("switched")
	returned := multicatest.NewState("returned")
	steps := []resource.TestStep{
		{Config: project(`""`), ConfigStateChecks: []statecheck.StateCheck{onDefault.Record()}},
		{Config: project("multica_issue_workflow.test.id"), ConfigStateChecks: []statecheck.StateCheck{switched.Record()}},
		{Config: project(`""`), ConfigStateChecks: []statecheck.StateCheck{returned.Record()}},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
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
	assertDestroyed(t, returned, "multica_project", getProject)
	assertDestroyed(t, returned, "multica_issue_workflow", getIssueWorkflow)
}

func TestAccIssueWorkflow_Query_ListsWorkflowAndOmitsDefault(t *testing.T) {
	//* Given
	name := testName("workflow-query")
	var id string
	defaultID := ""
	created := multicatest.NewState("created")
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: issueWorkflowConfig(name, "Implement the issue."),
			ConfigStateChecks: []statecheck.StateCheck{
				created.Record(),
				statecheck.ExpectKnownValue("multica_issue_workflow.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryStep("multica_issue_workflow", listed),
	}
	if acceptanceRun() {
		defaultID = defaultIssueWorkflowID(t)
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t, expectFinds("multica_issue_workflow", idOf(&id), idOf(&defaultID))...)
	assertDestroyed(t, created, "multica_issue_workflow", getIssueWorkflow)
}

// defaultIssueWorkflowID returns the ID of the workspace's Default workflow.
func defaultIssueWorkflowID(t *testing.T) string {
	t.Helper()
	if !acceptanceRun() {
		return ""
	}
	multicaClient := requireAcceptanceClient(t)
	workflows, err := multicaClient.IssueWorkflows.List(t.Context())
	if err != nil {
		t.Fatalf("IssueWorkflows.List() error = %v", err)
	}
	for _, workflow := range workflows {
		if workflow.IsDefault {
			return string(workflow.ID)
		}
	}
	t.Fatal("the workspace has no Default workflow")
	return ""
}

// getIssueWorkflow is the lookup assertDestroyed runs for multica_issue_workflow.
func getIssueWorkflow(ctx context.Context, c *client.Client, id string) error {
	_, err := c.IssueWorkflows.Get(ctx, client.IssueWorkflowID(id))
	return err
}
