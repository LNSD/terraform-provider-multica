package resources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func agentSettingsConfig(runtimeID, name, settings string) string {
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name       = %q
  runtime_id = %q
  %s
}
`, name, runtimeID, settings)
}

func TestAccAgent_Settings_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("agent-settings")
	// The server masks the gateway token on read; the plan after each apply
	// must still be empty.
	set := `
  conversation_starters = [
    { label = "Triage", prompt = "Triage the newest issue." },
    { label = "Summarise", prompt = "Summarise this week's work." },
  ]
  service_tier               = ""
  tool_details_visibility    = "restricted"
  composio_toolkit_allowlist = ["github", "slack"]
  runtime_config             = jsonencode({ mode = "gateway", gateway = { url = "https://gateway.example.com", token = "gateway-secret" } })
`
	cleared := `
  conversation_starters      = []
  tool_details_visibility    = "everyone"
  composio_toolkit_allowlist = []
  runtime_config             = jsonencode({})
`
	at := func(attribute string) tfjsonpath.Path { return tfjsonpath.New(attribute) }
	setState := multicatest.NewState("set")
	clearedState := multicatest.NewState("cleared")
	unsetting := multicatest.NewPlan("unsetting")
	steps := []resource.TestStep{
		{Config: agentSettingsConfig(runtimeID, name, set), ConfigStateChecks: []statecheck.StateCheck{setState.Record()}},
		{Config: agentSettingsConfig(runtimeID, name, cleared), ConfigStateChecks: []statecheck.StateCheck{clearedState.Record()}},
		{ResourceName: "multica_agent.test", ImportState: true, ImportStateVerify: true},
		{
			// Unset again, the settings are left as the server has them.
			Config:           agentSettingsConfig(runtimeID, name, ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{unsetting.Record()}},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives an agent and never deletes it.
	setState.Check(t,
		statecheck.ExpectKnownValue("multica_agent.test", at("conversation_starters").AtSliceIndex(1).AtMapKey("label"), knownvalue.StringExact("Summarise")),
		statecheck.ExpectKnownValue("multica_agent.test", at("service_tier"), knownvalue.StringExact("")),
		statecheck.ExpectKnownValue("multica_agent.test", at("tool_details_visibility"), knownvalue.StringExact("restricted")),
		statecheck.ExpectKnownValue("multica_agent.test", at("composio_toolkit_allowlist"), knownvalue.SetExact([]knownvalue.Check{
			knownvalue.StringExact("github"), knownvalue.StringExact("slack"),
		})),
	)
	clearedState.Check(t,
		statecheck.ExpectKnownValue("multica_agent.test", at("conversation_starters"), knownvalue.ListSizeExact(0)),
		statecheck.ExpectKnownValue("multica_agent.test", at("tool_details_visibility"), knownvalue.StringExact("everyone")),
		statecheck.ExpectKnownValue("multica_agent.test", at("composio_toolkit_allowlist"), knownvalue.SetSizeExact(0)),
		statecheck.ExpectKnownValue("multica_agent.test", at("runtime_config"), knownvalue.StringExact("{}")),
	)
	unsetting.Check(t, plancheck.ExpectEmptyPlan())
	assertSameID(t, "multica_agent.test", setState, clearedState)
}
