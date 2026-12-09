package datasources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccIssueView_LookupByName_FindsTheView(t *testing.T) {
	//* Given
	config := fmt.Sprintf(`
resource "multica_issue_view" "test" {
  name       = %q
  scope_type = "workspace"
  visibility = "private"
  query      = jsonencode({})
}

data "multica_issue_view" "test" {
  name       = multica_issue_view.test.name
  depends_on = [multica_issue_view.test]
}
`, testName("view"))

	checks := []statecheck.StateCheck{
		sameID("data.multica_issue_view.test", "multica_issue_view.test"),
		statecheck.ExpectKnownValue("data.multica_issue_view.test", tfjsonpath.New("scope_type"), knownvalue.StringExact("workspace")),
		statecheck.ExpectKnownValue("data.multica_issue_view.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
	}

	//* When
	applyAndCheck(t, config, checks)

	//* Then
	// applyAndCheck has failed t unless every check held.
}
