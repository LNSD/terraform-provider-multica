package resources_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/LNSD/terraform-provider-multica/internal/client"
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
		ProtoV6ProviderFactories: providerFactories,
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
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`execution_mode = "chat_turn"\s+needs\s+a\s+server\s+feature\s+flag`))
	assertNoWrites(t, server)
}

func TestAutopilotPlan_ChatTurnWithOnlyNewProjectFlagOn_PlansCreate(t *testing.T) {
	//* Given
	startFakeWithFlags(t, map[string]bool{client.FeatureMulticaV1: false, client.FeatureNewProject: true})
	planned := multicatest.NewPlan("planned")
	steps := []resource.TestStep{planOnlyStep(`
resource "multica_autopilot" "test" {
  title          = "only planned"
  assignee_type  = "agent"
  assignee_id    = "a0000000-0000-4000-8000-000000000001"
  project_id     = "b0000000-0000-4000-8000-000000000001"
  execution_mode = "chat_turn"
}
`, planned)}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	planned.Check(t, plancheck.ExpectResourceAction("multica_autopilot.test", plancheck.ResourceActionCreate))
}
