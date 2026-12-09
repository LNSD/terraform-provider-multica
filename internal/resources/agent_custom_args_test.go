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

func agentWithCustomArgs(name, customArgs string) string {
	config := `
resource "multica_agent" "test" {
  name       = "` + name + `"
  runtime_id = "r0000000-0000-4000-8000-000000000001"
`
	if customArgs != "" {
		config += "  custom_args = " + customArgs + "\n"
	}
	return config + "}\n"
}

func TestAgentPlan_WithCustomArgsUnsetAndArgsSetOutsideTerraform_PlansNoChange(t *testing.T) {
	//* Given
	fake := newAgentServer(t)
	replanned := multicatest.NewPlan("replanned")
	steps := []resource.TestStep{
		{Config: agentWithCustomArgs("a", "")},
		{
			PreConfig:        func() { fake.setAgentField("custom_args", []any{"--verbose"}) },
			Config:           agentWithCustomArgs("a", ""),
			PlanOnly:         true,
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPreRefresh: []plancheck.PlanCheck{replanned.Record()}},
		},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	replanned.Check(t, plancheck.ExpectEmptyPlan())
}

func TestAgentUpdate_WithCustomArgsUnset_SendsNoCustomArgs(t *testing.T) {
	//* Given
	fake := newAgentServer(t)
	steps := []resource.TestStep{
		{Config: agentWithCustomArgs("a", "")},
		{
			PreConfig: func() { fake.setAgentField("custom_args", []any{"--verbose"}) },
			Config:    agentWithCustomArgs("b", ""),
		},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	if value, sent := fake.lastUpdateField("custom_args"); sent {
		t.Errorf("update sent custom_args = %v, want no custom_args field", value)
	}
}

func TestAgentUpdate_WithEmptyCustomArgs_RemovesArgsSetOutsideTerraform(t *testing.T) {
	//* Given
	fake := newAgentServer(t)
	updated := multicatest.NewState("updated")
	steps := []resource.TestStep{
		{Config: agentWithCustomArgs("a", "[]")},
		{
			PreConfig:         func() { fake.setAgentField("custom_args", []any{"--verbose"}) },
			Config:            agentWithCustomArgs("a", "[]"),
			ConfigStateChecks: []statecheck.StateCheck{updated.Record()},
		},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	updated.Check(t, statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("custom_args"), knownvalue.ListSizeExact(0)))
	if args, _ := fake.agentField("custom_args").([]any); len(args) != 0 {
		t.Errorf("server custom_args = %v, want none", args)
	}
}

func TestAgentCreate_WithCustomArgsUnsetAndRedacted_StoresNull(t *testing.T) {
	//* Given
	fake := newAgentServer(t)
	fake.redact = true
	created := multicatest.NewState("created")
	replanned := multicatest.NewPlan("replanned")
	steps := []resource.TestStep{
		{Config: agentWithCustomArgs("a", ""), ConfigStateChecks: []statecheck.StateCheck{created.Record()}},
		{
			Config:           agentWithCustomArgs("a", ""),
			PlanOnly:         true,
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPreRefresh: []plancheck.PlanCheck{replanned.Record()}},
		},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t, statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("custom_args"), knownvalue.Null()))
	replanned.Check(t, plancheck.ExpectEmptyPlan())
}

func TestAgentImport_WithCustomArgsUnsetAndRedacted_PlansNoChange(t *testing.T) {
	//* Given
	fake := newAgentServer(t)
	fake.redact = true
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
` + agentWithCustomArgs("a", "")
	imported := multicatest.NewState("imported")
	replanned := multicatest.NewPlan("replanned")
	steps := []resource.TestStep{
		{Config: importing, ConfigStateChecks: []statecheck.StateCheck{imported.Record()}},
		{
			Config:           agentWithCustomArgs("a", ""),
			PlanOnly:         true,
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPreRefresh: []plancheck.PlanCheck{replanned.Record()}},
		},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	imported.Check(t, statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("custom_args"), knownvalue.Null()))
	replanned.Check(t, plancheck.ExpectEmptyPlan())
}
