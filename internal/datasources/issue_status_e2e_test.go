package datasources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccIssueStatus_LookupByName_FindsTheStatus(t *testing.T) {
	//* Given
	config := fmt.Sprintf(`
resource "multica_issue_status" "test" {
  name     = %q
  category = "started"
  color    = "#a855f7"
  icon     = "half"
}

data "multica_issue_status" "test" {
  name       = multica_issue_status.test.name
  depends_on = [multica_issue_status.test]
}
`, testName("status"))

	checks := []statecheck.StateCheck{
		sameID("data.multica_issue_status.test", "multica_issue_status.test"),
		statecheck.ExpectKnownValue("data.multica_issue_status.test", tfjsonpath.New("category"), knownvalue.StringExact("started")),
	}

	//* When
	applyAndCheck(t, config, checks)

	//* Then
	// applyAndCheck has failed t unless every check held.
}
