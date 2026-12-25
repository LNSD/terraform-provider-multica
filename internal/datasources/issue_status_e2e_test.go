package datasources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestAccIssueStatus_LookupByName_FindsTheStatus(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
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
`, multicatest.Name("status"))

	applied := multicatest.NewState("applied")
	steps := []resource.TestStep{{Config: config, ConfigStateChecks: []statecheck.StateCheck{applied.Record()}}}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: each resource's own test proves its destroy;
	// this test is about the lookup.
	applied.Check(t,
		sameID("data.multica_issue_status.test", "multica_issue_status.test"),
		statecheck.ExpectKnownValue("data.multica_issue_status.test", tfjsonpath.New("category"), knownvalue.StringExact("started")),
	)
}
