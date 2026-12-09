//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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

// captureAttr is a statecheck.StateCheck that stores the attribute name of
// the resource at address, for a later step or recorder to use. It fails
// only when the resource or attribute is not in state.
func captureAttr(address, name string, into *string) statecheck.StateCheck {
	return attrCapture{address: address, name: name, into: into}
}

type attrCapture struct {
	address, name string
	into          *string
}

func (c attrCapture) CheckState(_ context.Context, req statecheck.CheckStateRequest, resp *statecheck.CheckStateResponse) {
	for _, r := range req.State.Values.RootModule.Resources {
		if r.Address != c.address {
			continue
		}
		value, ok := r.AttributeValues[c.name].(string)
		if !ok {
			resp.Error = fmt.Errorf("%s has no string attribute %s in state", c.address, c.name)
			return
		}
		*c.into = value
		return
	}
	resp.Error = fmt.Errorf("%s is not in state", c.address)
}

// createIssueOnReview creates an issue of the project *projectID on the
// status *reviewKey, as a user would, and records its ID in issueID.
func createIssueOnReview(t *testing.T, cli *multicacli.CLI, projectID, reviewKey, issueID *string) func() {
	t.Helper()
	return func() {
		issue, err := cli.IssueCreate(t.Context(), "e2e-workflow-issue", *projectID, *reviewKey)
		if err != nil {
			t.Fatalf("creating the issue in Multica: %v", err)
		}
		*issueID = issue.ID
	}
}

// issueSnapshot records, at the step it is in, the issue *id as the server
// holds it.
type issueSnapshot struct {
	step  string
	issue multicacli.Issue
	err   error
}

// Record reads the issue through cli when its step runs. It never fails the
// step.
func (s *issueSnapshot) Record(cli *multicacli.CLI, id *string) statecheck.StateCheck {
	return issueRecorder{into: s, cli: cli, id: id}
}

// checkStatus fails t unless the recorded issue is on status.
func (s *issueSnapshot) checkStatus(t *testing.T, status string) {
	t.Helper()
	switch {
	case s.err != nil:
		t.Errorf("%s: %v", s.step, s.err)
	case s.issue.Status != status:
		t.Errorf("%s: issue status = %q, want %q", s.step, s.issue.Status, status)
	}
}

type issueRecorder struct {
	into *issueSnapshot
	cli  *multicacli.CLI
	id   *string
}

func (r issueRecorder) CheckState(ctx context.Context, _ statecheck.CheckStateRequest, _ *statecheck.CheckStateResponse) {
	r.into.err = testlib.Eventually(ctx, func(ctx context.Context) error {
		issue, err := r.cli.IssueGet(ctx, *r.id)
		r.into.issue = issue
		return err
	})
}

func TestIssueWorkflow_RemoveStatusInUse_MovesIssuesOnlyWhenMapped(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var projectID, reviewKey, workflowID, issueID string
	var failed multicatest.Errors
	final := multicatest.NewState("mapped")
	createdWorkflow := testlib.NewSnapshot[multicacli.Workflow]("created")
	createdProject := testlib.NewSnapshot[multicacli.Project]("created")
	restored := &issueSnapshot{step: "restored"}
	mappedWorkflow := testlib.NewSnapshot[multicacli.Workflow]("mapped")
	mappedIssue := &issueSnapshot{step: "mapped"}
	steps := []resource.TestStep{
		{
			Config: issueWorkflowConfig(true, ""),
			ConfigStateChecks: []statecheck.StateCheck{
				testlib.CaptureID("multica_project.test", &projectID),
				testlib.CaptureID("multica_issue_workflow.test", &workflowID),
				captureAttr("multica_issue_status.review", "key", &reviewKey),
				createdWorkflow.Record("multica_issue_workflow.test", cli.WorkflowGet),
				createdProject.Record("multica_project.test", cli.ProjectGet),
			},
		},
		{
			// Dropping the status its issue is on, without a mapping, fails
			// the plan and moves nothing.
			PreConfig: createIssueOnReview(t, cli, &projectID, &reviewKey, &issueID),
			Config:    issueWorkflowConfig(false, ""),
		},
		{
			// The issue is still on the review status.
			Config:            issueWorkflowConfig(true, ""),
			ConfigStateChecks: []statecheck.StateCheck{restored.Record(cli, &issueID)},
		},
		{
			Config: issueWorkflowConfig(false, `{ (multica_issue_status.review.key) = "in_progress" }`),
			ConfigStateChecks: []statecheck.StateCheck{
				mappedWorkflow.Record("multica_issue_workflow.test", cli.WorkflowGet),
				mappedIssue.Record(cli, &issueID),
				final.Record(),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	createdWorkflow.Check(t, func(workflow multicacli.Workflow) []testlib.Field {
		if len(workflow.Steps) < 3 {
			return []testlib.Field{{Name: "step count", Got: fmt.Sprint(len(workflow.Steps)), Want: "5"}}
		}
		reviewKey := workflow.Steps[2].StatusKey
		fields := expectWorkflowKeys("todo", "in_progress", reviewKey, "done", "cancelled")(workflow)
		return append(fields,
			testlib.Field{Name: "review handler", Got: workflow.Steps[2].Handler.Type, Want: "project_lead"},
			testlib.Field{Name: "review instructions", Got: workflow.Steps[2].Instructions, Want: "Review the change."},
		)
	})
	createdProject.Check(t, func(project multicacli.Project) []testlib.Field {
		return []testlib.Field{{Name: "workflow_id", Got: testlib.Optional(project.WorkflowID), Want: workflowID}}
	})
	failed.Match(t, regexp.MustCompile(`Issues would have to move`))
	restored.checkStatus(t, reviewKey)
	mappedWorkflow.Check(t, expectWorkflowKeys("todo", "in_progress", "done", "cancelled"))
	mappedIssue.checkStatus(t, "in_progress")
	testlib.AssertDestroyed(t, final, "multica_issue_workflow", cli.WorkflowGet)
}
