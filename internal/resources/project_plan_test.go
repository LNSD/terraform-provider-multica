package resources_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestProjectPlan_MembersOnWorkspaceProject_FailsPlan(t *testing.T) {
	//* Given
	var failed multicatest.Errors
	steps := []resource.TestStep{{Config: `
resource "multica_project" "test" {
  title      = "never created"
  member_ids = []
}
`}}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the plan fails, so the test creates nothing.
	failed.Match(t, regexp.MustCompile(`Project members need a private project`))
}
