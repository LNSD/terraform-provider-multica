package resources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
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

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: agentWithCustomArgs("a", "")},
			{
				PreConfig: func() { fake.setAgentField("custom_args", []any{"--verbose"}) },
				Config:    agentWithCustomArgs("a", ""),
				PlanOnly:  true,
			},
		},
	})
	//* Then
	// The framework fails a PlanOnly step whose plan is not empty.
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
	steps := []resource.TestStep{
		{Config: agentWithCustomArgs("a", "[]")},
		{
			PreConfig: func() { fake.setAgentField("custom_args", []any{"--verbose"}) },
			Config:    agentWithCustomArgs("a", "[]"),
			Check:     resource.TestCheckResourceAttr("multica_agent.test", "custom_args.#", "0"),
		},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	if args, _ := fake.agentField("custom_args").([]any); len(args) != 0 {
		t.Errorf("server custom_args = %v, want none", args)
	}
}

func TestAgentCreate_WithCustomArgsUnsetAndRedacted_StoresNull(t *testing.T) {
	//* Given
	fake := newAgentServer(t)
	fake.redact = true
	steps := []resource.TestStep{
		{
			Config: agentWithCustomArgs("a", ""),
			Check:  resource.TestCheckNoResourceAttr("multica_agent.test", "custom_args.#"),
		},
		// The framework also fails a step whose next plan is not empty.
		{Config: agentWithCustomArgs("a", ""), PlanOnly: true},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.UnitTest has failed t unless custom_args stayed null.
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
	steps := []resource.TestStep{
		{Config: importing, Check: checkAttributeAbsent("multica_agent.test", "custom_args.#")},
		// The framework fails a plan-only step whose plan is not empty.
		{Config: agentWithCustomArgs("a", ""), PlanOnly: true},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.UnitTest has failed t unless the import stored custom_args as null.
}

// checkAttributeAbsent fails unless the resource's state has no such key at
// all; resource.TestCheckNoResourceAttr also accepts a count of "0".
func checkAttributeAbsent(name, key string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		attributes := state.RootModule().Resources[name].Primary.Attributes
		if value, ok := attributes[key]; ok {
			return fmt.Errorf("%s %s = %s, want null", name, key, value)
		}
		return nil
	}
}
