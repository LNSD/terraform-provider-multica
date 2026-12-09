package resources_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func systemWakeupConfig(enabled bool, instruction string) string {
	return fmt.Sprintf(`
resource "multica_system_wakeup" "test" {
  rule        = "child_done"
  enabled     = %t
  instruction = %q
}
`, enabled, instruction)
}

// systemWakeupStored fails unless Multica holds the child_done default given.
func systemWakeupStored(ctx context.Context, enabled bool, instruction string) error {
	multicaClient, err := acceptanceClient()
	if err != nil {
		return err
	}
	rule, err := multicaClient.SystemWakeups.Get(ctx, client.SystemWakeupRuleChildDone)
	if err != nil {
		return err
	}
	if rule.Enabled != enabled || rule.Instruction != instruction {
		return fmt.Errorf("child_done is enabled=%t instruction=%q, want enabled=%t instruction=%q", rule.Enabled, rule.Instruction, enabled, instruction)
	}
	return nil
}

// expectSystemWakeupStored is a statecheck.StateCheck that runs
// systemWakeupStored after a step.
type expectSystemWakeupStored struct {
	enabled     bool
	instruction string
}

// CheckState reads the child_done default from Multica.
func (e expectSystemWakeupStored) CheckState(ctx context.Context, _ statecheck.CheckStateRequest, resp *statecheck.CheckStateResponse) {
	resp.Error = systemWakeupStored(ctx, e.enabled, e.instruction)
}

// The test changes the workspace's child_done default and leaves it as
// Multica ships it, so run it only against a disposable workspace.
func TestAccSystemWakeup_AdoptChangeImportForget_ConvergesWithConfig(t *testing.T) {
	//* Given
	requireServerEnv(t)
	const resourceName = "multica_system_wakeup.test"
	importID := os.Getenv(envWorkspace) + "/child_done"
	steps := []resource.TestStep{
		{
			// Multica trims the instruction, so surrounding whitespace fails the plan.
			Config:      systemWakeupConfig(true, "Advance the next stage.\n"),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Invalid system wakeup instruction`),
		},
		{
			Config: systemWakeupConfig(false, "Advance the next stage."),
			ConfigStateChecks: []statecheck.StateCheck{
				expectSystemWakeupStored{false, "Advance the next stage."},
				statecheck.ExpectKnownValue(resourceName, tfjsonpath.New("workspace_id"), knownvalue.StringExact(os.Getenv(envWorkspace))),
				statecheck.ExpectKnownValue(resourceName, tfjsonpath.New("builtin_instruction"), knownvalue.NotNull()),
			},
		},
		{
			Config:           systemWakeupConfig(false, "Advance the next stage."),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
		},
		{
			ResourceName:                         resourceName,
			ImportState:                          true,
			ImportStateId:                        importID,
			ImportStateVerify:                    true,
			ImportStateVerifyIdentifierAttribute: "rule",
		},
		{ResourceName: resourceName, ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
		{
			// Back to what Multica ships: on, with the built-in instruction.
			Config: systemWakeupConfig(true, ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate)},
			},
			ConfigStateChecks: []statecheck.StateCheck{expectSystemWakeupStored{true, ""}},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		// Destroy changes nothing.
		CheckDestroy: func(*terraform.State) error {
			return systemWakeupStored(t.Context(), true, "")
		},
		Steps: steps,
	})

	//* Then
	// resource.Test has run every step's checks and CheckDestroy, and failed t
	// on a mismatch.
}
