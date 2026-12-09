package resources_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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
	planned := multicatest.NewPlan("planned")
	steps := []resource.TestStep{
		{Config: agentWithCustomEnv("")},
		{
			PreConfig:        fake.setEnvOutside,
			Config:           agentWithCustomEnv(""),
			PlanOnly:         true,
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{planned.Record()}},
		},
		{Config: agentWithCustomEnv("")},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	planned.Check(t, plancheck.ExpectEmptyPlan())
	if calls := fake.envCallCount(); calls != 0 {
		t.Errorf("env endpoint calls = %d, want 0", calls)
	}
}

func TestAgentRead_WithCustomEnvUnsetAndEnvEndpointsRefused_Succeeds(t *testing.T) {
	//* Given
	fake := newAgentServer(t)
	refreshed := multicatest.NewPlan("refreshed")
	steps := []resource.TestStep{
		{Config: agentWithCustomEnv("")},
		{
			PreConfig: func() {
				fake.setEnvOutside()
				fake.refuseEnvCalls()
			},
			RefreshState:      true,
			RefreshPlanChecks: resource.RefreshPlanChecks{PostRefresh: []plancheck.PlanCheck{refreshed.Record()}},
		},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	refreshed.Check(t, plancheck.ExpectEmptyPlan())
}

func TestAgentUpdate_WithCustomEnvRemovedFromConfig_PlansNoChangeAndWritesNothing(t *testing.T) {
	//* Given
	fake := newAgentServer(t)
	planned := multicatest.NewPlan("planned")
	applied := multicatest.NewState("applied")
	steps := []resource.TestStep{
		{Config: agentWithCustomEnv(`{ A = "1" }`)},
		{
			Config:           agentWithCustomEnv(""),
			PlanOnly:         true,
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{planned.Record()}},
		},
		{Config: agentWithCustomEnv(""), ConfigStateChecks: []statecheck.StateCheck{applied.Record()}},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	planned.Check(t, plancheck.ExpectEmptyPlan())
	applied.Check(t, statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("custom_env").AtMapKey("A"), knownvalue.StringExact("1")))
	// A write would have sent {} and cleared it.
	if value := fake.envValue("A"); value != "1" {
		t.Errorf("server custom_env.A = %v, want 1", value)
	}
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
	imported := multicatest.NewState("imported")
	planned := multicatest.NewPlan("planned")
	steps := []resource.TestStep{
		{Config: importing, ConfigStateChecks: []statecheck.StateCheck{imported.Record()}},
		{
			Config:           agentWithCustomEnv(""),
			PlanOnly:         true,
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{planned.Record()}},
		},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	imported.Check(t, statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("custom_env"), knownvalue.Null()))
	planned.Check(t, plancheck.ExpectEmptyPlan())
	if calls := fake.envCallCount(); calls != 0 {
		t.Errorf("env endpoint calls = %d, want 0", calls)
	}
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
	steps := []resource.TestStep{
		{Config: writeOnly},
		{PreConfig: fake.setEnvOutside, Config: agentWithCustomEnv("")},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// Only the version leaves state; the env endpoint is not called.
	if calls := fake.envCallCount(); calls != 0 {
		t.Errorf("env endpoint calls = %d, want 0", calls)
	}
}
