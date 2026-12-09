package resources_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func agentWithCustomEnv(customEnv string) string {
	config := `
resource "multica_agent" "test" {
  name       = "a"
  runtime_id = "r0000000-0000-4000-8000-000000000001"
`
	if customEnv != "" {
		config += "  custom_env = " + customEnv + "\n"
	}
	return config + "}\n"
}

func TestAgentPlan_WithCustomEnvUnsetAndEnvSetOutsideTerraform_PlansNoChange(t *testing.T) {
	//* Given
	fake := newAgentServer(t)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: agentWithCustomEnv("")},
			{
				PreConfig: fake.setEnvOutside,
				Config:    agentWithCustomEnv(""),
				PlanOnly:  true,
			},
			//* Then
			{Config: agentWithCustomEnv(""), Check: fake.checkEnvCalls(t, 0)},
		},
	})
}

func TestAgentRead_WithCustomEnvUnsetAndEnvEndpointsRefused_Succeeds(t *testing.T) {
	//* Given
	fake := newAgentServer(t)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: agentWithCustomEnv("")},
			{
				PreConfig: func() {
					fake.setEnvOutside()
					fake.refuseEnvCalls()
				},
				//* Then
				RefreshState: true,
			},
		},
	})
}

func TestAgentUpdate_WithCustomEnvRemovedFromConfig_PlansNoChangeAndWritesNothing(t *testing.T) {
	//* Given
	fake := newAgentServer(t)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: agentWithCustomEnv(`{ A = "1" }`)},
			{Config: agentWithCustomEnv(""), PlanOnly: true},
			{
				PreConfig: fake.resetEnvCalls,
				Config:    agentWithCustomEnv(""),
				//* Then
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("multica_agent.test", "custom_env.A", "1"),
					// A write would have sent {} and cleared it.
					func(*terraform.State) error {
						if value := fake.envValue("A"); value != "1" {
							t.Errorf("server custom_env.A = %v, want 1", value)
						}
						return nil
					},
				),
			},
		},
	})
}

func TestAgentImport_WithCustomEnvUnset_PlansNoChange(t *testing.T) {
	//* Given
	fake := newAgentServer(t)
	fake.env = map[string]any{"SECRET": "from-ui"}
	fake.agent = map[string]any{
		"id":                   fakeAgentID,
		"name":                 "a",
		"runtime_id":           "r0000000-0000-4000-8000-000000000001",
		"max_concurrent_tasks": 1,
		"skills":               []any{},
	}
	importing := `
import {
  to = multica_agent.test
  id = "a0000000-0000-4000-8000-000000000001"
}
` + agentWithCustomEnv("")

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: importing,
				//* Then
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr("multica_agent.test", "custom_env.%"),
					fake.checkEnvCalls(t, 0),
				),
			},
			{Config: agentWithCustomEnv(""), PlanOnly: true},
		},
	})
}

func TestAgentUpdate_WithCustomEnvWORemovedFromConfig_KeepsServerEnv(t *testing.T) {
	//* Given
	fake := newAgentServer(t)
	writeOnly := `
resource "multica_agent" "test" {
  name                  = "a"
  runtime_id            = "r0000000-0000-4000-8000-000000000001"
  custom_env_wo         = { A = "1" }
  custom_env_wo_version = 1
}
`

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: writeOnly},
			{
				PreConfig: fake.setEnvOutside,
				Config:    agentWithCustomEnv(""),
				//* Then
				// Only the version leaves state; the env endpoint is not called.
				Check: fake.checkEnvCalls(t, 0),
			},
		},
	})
}
