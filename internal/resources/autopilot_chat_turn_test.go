package resources_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestAutopilotConfig_ChatTurnWithoutProject_FailsValidation(t *testing.T) {
	//* Given
	startFakeMultica(t)
	var failed multicatest.Errors
	steps := []resource.TestStep{{Config: `
resource "multica_autopilot" "test" {
  title          = "never created"
  assignee_type  = "agent"
  assignee_id    = "a0000000-0000-4000-8000-000000000001"
  execution_mode = "chat_turn"
}
`}}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`Autopilot chat turn needs a project`))
}

func TestAutopilotPlan_ChatTurnWithFeatureFlagOff_FailsAndWritesNothing(t *testing.T) {
	//* Given
	server := startFakeWithFlagOff(t)
	var failed multicatest.Errors
	steps := []resource.TestStep{{Config: `
resource "multica_autopilot" "test" {
  title          = "never created"
  assignee_type  = "agent"
  assignee_id    = "a0000000-0000-4000-8000-000000000001"
  project_id     = "b0000000-0000-4000-8000-000000000001"
  execution_mode = "chat_turn"
}
`}}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`execution_mode = "chat_turn"\s+needs\s+the\s+server's\s+multica_v1`))
	assertNoWrites(t, server)
}
