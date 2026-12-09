//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
)

// issueWorkflowConfig declares a status, a workflow that lists it with a
// project_lead handoff when withReview, and a project using the workflow.
// mapping is the workflow's status_mapping, or "" for none.
func issueWorkflowConfig(withReview bool, mapping string) string {
	reviewStep := ""
	if withReview {
		reviewStep = `
    {
      status_key      = multica_issue_status.review.key
      handler         = { type = "project_lead" }
      instructions    = "Review the change."
      next_status_key = "done"
    },`
	}
	statusMapping := ""
	if mapping != "" {
		statusMapping = "status_mapping = " + mapping
	}
	return fmt.Sprintf(`
resource "multica_issue_status" "review" {
  name     = "e2e-review"
  category = "started"
}

resource "multica_issue_workflow" "test" {
  name        = "e2e-workflow"
  description = "e2e test"
  steps = [
    { status_key = "todo" },
    { status_key = "in_progress" },%s
    { status_key = "done" },
    { status_key = "cancelled" },
  ]
  %s
}

resource "multica_project" "test" {
  title       = "e2e-workflow-project"
  workflow_id = multica_issue_workflow.test.id
}
`, reviewStep, statusMapping)
}

// expectWorkflowKeys expects the server's workflow to list keys, in order.
// reviewKey stands for the key Multica gave the e2e-review status.
func expectWorkflowKeys(keys ...string) func(multicacli.Workflow) []testlib.Field {
	return func(workflow multicacli.Workflow) []testlib.Field {
		got := make([]string, len(workflow.Steps))
		for i, step := range workflow.Steps {
			got[i] = step.StatusKey
		}
		return []testlib.Field{
			{Name: "name", Got: workflow.Name, Want: "e2e-workflow"},
			{Name: "status keys", Got: fmt.Sprint(got), Want: fmt.Sprint(keys)},
		}
	}
}

// createIssueOnReview creates an issue of the project on the e2e-review
// status, as a user would, and records its ID in issueID.
func createIssueOnReview(cli *multicacli.CLI, issueID *string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		project, err := testlib.ResourceID(state, "multica_project.test")
		if err != nil {
			return err
		}
		review, err := testlib.Attribute(state, "multica_issue_status.review", "key")
		if err != nil {
			return err
		}
		issue, err := cli.IssueCreate(context.Background(), "e2e-workflow-issue", project, review)
		if err != nil {
			return err
		}
		*issueID = issue.ID
		return nil
	}
}

// checkIssueStatus checks that the issue is on the status.
func checkIssueStatus(cli *multicacli.CLI, issueID *string, status string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		return testlib.Eventually(func(ctx context.Context) error {
			issue, err := cli.IssueGet(ctx, *issueID)
			if err != nil {
				return err
			}
			if issue.Status != status {
				return fmt.Errorf("issue status = %q, want %q", issue.Status, status)
			}
			return nil
		})
	}
}

// checkIssueOnReview checks that the issue is on the e2e-review status.
func checkIssueOnReview(cli *multicacli.CLI, issueID *string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		review, err := testlib.Attribute(state, "multica_issue_status.review", "key")
		if err != nil {
			return err
		}
		return checkIssueStatus(cli, issueID, review)(state)
	}
}

func TestIssueWorkflow_RemoveStatusInUse_MovesIssuesOnlyWhenMapped(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var issueID string
	checkProjectWorkflow := func(state *terraform.State) error {
		workflowID, err := testlib.ResourceID(state, "multica_issue_workflow.test")
		if err != nil {
			return err
		}
		expect := func(project multicacli.Project) []testlib.Field {
			return []testlib.Field{{Name: "workflow_id", Got: testlib.Optional(project.WorkflowID), Want: workflowID}}
		}
		return testlib.CheckServerState("multica_project.test", cli.ProjectGet, expect)(state)
	}
	steps := []resource.TestStep{
		{
			Config: issueWorkflowConfig(true, ""),
			Check: resource.ComposeAggregateTestCheckFunc(
				testlib.CheckServerState("multica_issue_workflow.test", cli.WorkflowGet, func(workflow multicacli.Workflow) []testlib.Field {
					reviewKey := workflow.Steps[2].StatusKey
					fields := expectWorkflowKeys("todo", "in_progress", reviewKey, "done", "cancelled")(workflow)
					return append(fields,
						testlib.Field{Name: "review handler", Got: workflow.Steps[2].Handler.Type, Want: "project_lead"},
						testlib.Field{Name: "review instructions", Got: workflow.Steps[2].Instructions, Want: "Review the change."},
					)
				}),
				checkProjectWorkflow,
				createIssueOnReview(cli, &issueID),
			),
		},
		{
			// Dropping the status its issue is on, without a mapping, fails
			// the plan and moves nothing.
			Config:      issueWorkflowConfig(false, ""),
			ExpectError: regexp.MustCompile(`Issues would have to move`),
		},
		{
			// The issue is still on the review status.
			Config: issueWorkflowConfig(true, ""),
			Check:  checkIssueOnReview(cli, &issueID),
		},
		{
			Config: issueWorkflowConfig(false, `{ (multica_issue_status.review.key) = "in_progress" }`),
			Check: resource.ComposeAggregateTestCheckFunc(
				testlib.CheckServerState("multica_issue_workflow.test", cli.WorkflowGet, expectWorkflowKeys("todo", "in_progress", "done", "cancelled")),
				checkIssueStatus(cli, &issueID, "in_progress"),
			),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
		CheckDestroy:             testlib.CheckDestroyed("multica_issue_workflow", cli.WorkflowGet),
	})

	//* Then
	// resource.Test has run every step's Check and CheckDestroy, and failed t
	// on a mismatch.
}
