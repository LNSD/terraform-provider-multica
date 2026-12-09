package datasources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccIssueWorkflow_LookupByName_FindsTheWorkflow(t *testing.T) {
	//* Given
	config := fmt.Sprintf(`
resource "multica_issue_workflow" "test" {
  name  = %q
  steps = [{ status_key = "todo" }, { status_key = "in_progress" }, { status_key = "done" }, { status_key = "cancelled" }]
}

data "multica_issue_workflow" "test" {
  name       = multica_issue_workflow.test.name
  depends_on = [multica_issue_workflow.test]
}

data "multica_issue_workflow" "default" {
  name = "Default"
}
`, testName("workflow"))

	checks := []statecheck.StateCheck{
		sameID("data.multica_issue_workflow.test", "multica_issue_workflow.test"),
		statecheck.ExpectKnownValue("data.multica_issue_workflow.test", tfjsonpath.New("is_default"), knownvalue.Bool(false)),
		statecheck.ExpectKnownValue("data.multica_issue_workflow.test", tfjsonpath.New("status_keys"), knownvalue.ListExact([]knownvalue.Check{
			knownvalue.StringExact("todo"), knownvalue.StringExact("in_progress"), knownvalue.StringExact("done"), knownvalue.StringExact("cancelled"),
		})),
		statecheck.ExpectKnownValue("data.multica_issue_workflow.default", tfjsonpath.New("is_default"), knownvalue.Bool(true)),
	}

	//* When
	applyAndCheck(t, config, checks)

	//* Then
	// applyAndCheck has failed t unless every check held.
}
