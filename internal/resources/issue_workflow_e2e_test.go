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
	steps := []resource.TestStep{
		{
			Config: issueWorkflowConfig(name, "Implement the issue."),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_issue_workflow.test", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_issue_workflow.test", tfjsonpath.New("description"), knownvalue.StringExact("")),
				statecheck.ExpectKnownValue("multica_issue_workflow.test", tfjsonpath.New("steps").AtSliceIndex(2).AtMapKey("handler").AtMapKey("type"), knownvalue.StringExact("project_lead")),
			},
		},
		{
			Config: issueWorkflowConfig(name+"-renamed", "Implement and test the issue."),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_issue_workflow.test", plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_issue_workflow.test", tfjsonpath.New("name"), knownvalue.StringExact(name+"-renamed")),
				statecheck.ExpectKnownValue("multica_issue_workflow.test", tfjsonpath.New("steps").AtSliceIndex(2).AtMapKey("instructions"), knownvalue.StringExact("Implement and test the issue.")),
			},
		},
		{ResourceName: "multica_issue_workflow.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_issue_workflow.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkIssueWorkflowDestroyed(t),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks, and the plan after
	// each apply was empty.
}

func TestAccIssueWorkflow_StepsOutOfOrder_FailsPlan(t *testing.T) {
	//* Given
	requireServerEnv(t)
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
			ExpectError: regexp.MustCompile(`Workflow steps not in Multica's order`),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the plan fails, so the test creates nothing.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has failed t unless the plan failed.
}

func TestAccIssueWorkflow_ImportDefault_Refuses(t *testing.T) {
	//* Given
	requireServerEnv(t)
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
			ExpectError: regexp.MustCompile(`Default workflow cannot be managed`),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the plan fails, so the test creates nothing.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has failed t unless the import was refused.
}

func TestAccProject_WorkflowIDOfDefault_FailsPlan(t *testing.T) {
	//* Given
	requireServerEnv(t)
	steps := []resource.TestStep{
		{
			Config: fmt.Sprintf(`
resource "multica_project" "test" {
  title       = %q
  workflow_id = %q
}
`, testName("project-default-workflow"), defaultIssueWorkflowID(t)),
			ExpectError: regexp.MustCompile(`Default workflow named by its ID`),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the plan fails, so the test creates nothing.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has failed t unless the plan failed.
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
	steps := []resource.TestStep{
		{
			Config: project(`""`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("workflow_id"), knownvalue.StringExact("")),
			},
		},
		{
			Config: project("multica_issue_workflow.test.id"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.CompareValuePairs(
					"multica_project.test", tfjsonpath.New("workflow_id"),
					"multica_issue_workflow.test", tfjsonpath.New("id"),
					compare.ValuesSame(),
				),
			},
		},
		{
			Config: project(`""`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("workflow_id"), knownvalue.StringExact("")),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             resource.ComposeAggregateTestCheckFunc(checkProjectDestroyed(t), checkIssueWorkflowDestroyed(t)),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks, and the plan after
	// each apply was empty.
}

func TestAccIssueWorkflow_Query_ListsWorkflowAndOmitsDefault(t *testing.T) {
	//* Given
	name := testName("workflow-query")
	var id string
	defaultID := ""
	steps := []resource.TestStep{
		{
			Config: issueWorkflowConfig(name, "Implement the issue."),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_issue_workflow.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryFinds("multica_issue_workflow", idOf(&id), idOf(&defaultID)),
	}
	if acceptanceRun() {
		defaultID = defaultIssueWorkflowID(t)
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkIssueWorkflowDestroyed(t),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run the query checks and failed t on a mismatch.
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

// getIssueWorkflow is the lookup checkDestroyed runs for multica_issue_workflow.
func getIssueWorkflow(ctx context.Context, c *client.Client, id string) error {
	_, err := c.IssueWorkflows.Get(ctx, client.IssueWorkflowID(id))
	return err
}

// checkIssueWorkflowDestroyed is the CheckDestroy of every multica_issue_workflow test.
func checkIssueWorkflowDestroyed(t *testing.T) resource.TestCheckFunc {
	t.Helper()
	return checkDestroyed(t, "multica_issue_workflow", getIssueWorkflow)
}
