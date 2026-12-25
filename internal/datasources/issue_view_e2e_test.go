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

func TestAccIssueView_LookupByName_FindsTheView(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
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
`, multicatest.Name("view"))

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
		sameID("data.multica_issue_view.test", "multica_issue_view.test"),
		statecheck.ExpectKnownValue("data.multica_issue_view.test", tfjsonpath.New("scope_type"), knownvalue.StringExact("workspace")),
		statecheck.ExpectKnownValue("data.multica_issue_view.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
	)
}
