package resources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// agentPermissionConfig is an agent with the given permission lines, next to
// a lookup of the workspace owner for member targets.
func agentPermissionConfig(runtimeID, name, email, permissionLines string) string {
	return fmt.Sprintf(`
data "multica_workspace_member" "owner" {
  email = %q
}

resource "multica_agent" "test" {
  name       = %q
  runtime_id = %q
  %s
}
`, email, name, runtimeID, permissionLines)
}

const (
	privatePermission   = `permission_mode = "private"`
	workspacePermission = `invocation_targets = [{ type = "workspace" }]`
	memberPermission    = `
  permission_mode    = "public_to"
  invocation_targets = [{ type = "member", id = data.multica_workspace_member.owner.user_id }]`
	// The server does not check that the team exists.
	teamPermission = `invocation_targets = [{ type = "team", id = "11111111-1111-4111-8111-111111111111" }]`
)

func TestAccAgent_PermissionModes_ConvergeAndImport(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	email := multicatest.RequireMemberEmail(t)
	name := multicatest.Name("agent-permission")
	private := multicatest.NewState("private")
	workspace := multicatest.NewState("workspace")
	member := multicatest.NewState("member")
	team := multicatest.NewState("team")
	privateAgain := multicatest.NewState("private again")
	steps := []resource.TestStep{
		{Config: agentPermissionConfig(runtimeID, name, email, privatePermission), ConfigStateChecks: []statecheck.StateCheck{private.Record()}},
		{ResourceName: "multica_agent.test", ImportState: true, ImportStateVerify: true},
		{Config: agentPermissionConfig(runtimeID, name, email, workspacePermission), ConfigStateChecks: []statecheck.StateCheck{workspace.Record()}},
		{ResourceName: "multica_agent.test", ImportState: true, ImportStateVerify: true},
		{Config: agentPermissionConfig(runtimeID, name, email, memberPermission), ConfigStateChecks: []statecheck.StateCheck{member.Record()}},
		{ResourceName: "multica_agent.test", ImportState: true, ImportStateVerify: true},
		{Config: agentPermissionConfig(runtimeID, name, email, teamPermission), ConfigStateChecks: []statecheck.StateCheck{team.Record()}},
		{Config: agentPermissionConfig(runtimeID, name, email, privatePermission), ConfigStateChecks: []statecheck.StateCheck{privateAgain.Record()}},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives an agent and never deletes it.
	private.Check(t,
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("permission_mode"), knownvalue.StringExact("private")),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets"), knownvalue.Null()),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
	)
	workspace.Check(t,
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("permission_mode"), knownvalue.StringExact("public_to")),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets"), knownvalue.ListSizeExact(1)),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets").AtSliceIndex(0).AtMapKey("type"), knownvalue.StringExact("workspace")),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets").AtSliceIndex(0).AtMapKey("id"), knownvalue.Null()),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("visibility"), knownvalue.StringExact("workspace")),
	)
	member.Check(t,
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("permission_mode"), knownvalue.StringExact("public_to")),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets"), knownvalue.ListSizeExact(1)),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets").AtSliceIndex(0).AtMapKey("type"), knownvalue.StringExact("member")),
		statecheck.CompareValuePairs("multica_agent.test", tfjsonpath.New("invocation_targets").AtSliceIndex(0).AtMapKey("id"), "data.multica_workspace_member.owner", tfjsonpath.New("user_id"), compare.ValuesSame()),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
	)
	team.Check(t,
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets"), knownvalue.ListSizeExact(1)),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets").AtSliceIndex(0).AtMapKey("type"), knownvalue.StringExact("team")),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets").AtSliceIndex(0).AtMapKey("id"), knownvalue.StringExact("11111111-1111-4111-8111-111111111111")),
	)
	privateAgain.Check(t,
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("permission_mode"), knownvalue.StringExact("private")),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets"), knownvalue.Null()),
	)
	assertSameID(t, "multica_agent.test", private, workspace, member, team, privateAgain)
}

func TestAccAgent_VisibilityOverAllowList_ReplacesTheAllowList(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	email := multicatest.RequireMemberEmail(t)
	name := multicatest.Name("agent-allow-list")
	settingVisibility := multicatest.NewPlan("setting visibility")
	visibilitySet := multicatest.NewState("visibility set")
	steps := []resource.TestStep{
		{Config: agentPermissionConfig(runtimeID, name, email, memberPermission)},
		{
			// The allow-list reads back as visibility "private", yet setting
			// visibility "private" must plan the change that replaces it. The
			// deprecated attribute still applies.
			Config:            agentPermissionConfig(runtimeID, name, email, `visibility = "private"`),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{settingVisibility.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{visibilitySet.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives an agent and never deletes it.
	settingVisibility.Check(t, plancheck.ExpectResourceAction("multica_agent.test", plancheck.ResourceActionUpdate))
	visibilitySet.Check(t,
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("permission_mode"), knownvalue.StringExact("private")),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets"), knownvalue.Null()),
	)
}
