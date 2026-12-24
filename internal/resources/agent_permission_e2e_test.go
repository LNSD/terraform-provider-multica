package resources_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// envMemberEmail names the email of the user who owns the acceptance
// workspace, its only member.
const envMemberEmail = "MULTICA_TEST_MEMBER_EMAIL"

// requireMemberEmail returns the owner's email, failing an acceptance run
// that lacks it.
func requireMemberEmail(t *testing.T) string {
	t.Helper()
	email := os.Getenv(envMemberEmail)
	if email == "" && acceptanceRun() {
		t.Fatalf("%s must be set for acceptance tests", envMemberEmail)
	}
	return email
}

// agentPermissionConfig is an agent with the given permission lines, next to
// a lookup of the workspace owner for member targets.
func agentPermissionConfig(runtimeID, name, email, description, permissionLines string) string {
	return fmt.Sprintf(`
data "multica_workspace_member" "owner" {
  email = %q
}

resource "multica_agent" "test" {
  name        = %q
  description = %q
  runtime_id  = %q
  %s
}
`, email, name, description, runtimeID, permissionLines)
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
	runtimeID := requireAcceptanceEnv(t)
	email := requireMemberEmail(t)
	name := testName("agent-permission")
	config := func(permission string) string {
		return agentPermissionConfig(runtimeID, name, email, "permission", permission)
	}
	private := multicatest.NewState("private")
	workspace := multicatest.NewState("workspace")
	member := multicatest.NewState("member")
	team := multicatest.NewState("team")
	privateAgain := multicatest.NewState("private again")
	steps := []resource.TestStep{
		{Config: config(privatePermission), ConfigStateChecks: []statecheck.StateCheck{private.Record()}},
		{ResourceName: "multica_agent.test", ImportState: true, ImportStateVerify: true},
		{Config: config(workspacePermission), ConfigStateChecks: []statecheck.StateCheck{workspace.Record()}},
		{ResourceName: "multica_agent.test", ImportState: true, ImportStateVerify: true},
		{Config: config(memberPermission), ConfigStateChecks: []statecheck.StateCheck{member.Record()}},
		{ResourceName: "multica_agent.test", ImportState: true, ImportStateVerify: true},
		{Config: config(teamPermission), ConfigStateChecks: []statecheck.StateCheck{team.Record()}},
		{Config: config(privatePermission), ConfigStateChecks: []statecheck.StateCheck{privateAgain.Record()}},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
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
	// No destroy assertion: the API archives an agent and never deletes it.
}

func TestAccAgent_UndeclaredPermission_KeepsAllowListSetOutsideTerraform(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	email := requireMemberEmail(t)
	name := testName("agent-allow-list")
	var agentID, ownerID string
	edited := multicatest.NewState("edited outside")
	settingVisibility := multicatest.NewPlan("setting visibility")
	visibilitySet := multicatest.NewState("visibility set")
	steps := []resource.TestStep{
		{
			Config: agentPermissionConfig(runtimeID, name, email, "first", ""),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("id"), captureString{&agentID}),
				statecheck.ExpectKnownValue("data.multica_workspace_member.owner", tfjsonpath.New("user_id"), captureString{&ownerID}),
			},
		},
		{
			// A member allow-list set in the UI, then an unrelated change.
			PreConfig:         func() { setAgentPermission(t, agentID, ownerID) },
			Config:            agentPermissionConfig(runtimeID, name, email, "second", ""),
			ConfigStateChecks: []statecheck.StateCheck{edited.Record()},
		},
		{
			// The allow-list reads back as visibility "private", yet setting
			// visibility "private" must plan the change that replaces it. The
			// deprecated attribute still applies.
			Config:            agentPermissionConfig(runtimeID, name, email, "second", `visibility = "private"`),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{settingVisibility.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{visibilitySet.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	edited.Check(t,
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("description"), knownvalue.StringExact("second")),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("permission_mode"), knownvalue.StringExact("public_to")),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets"), knownvalue.ListSizeExact(1)),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets").AtSliceIndex(0).AtMapKey("type"), knownvalue.StringExact("member")),
		statecheck.CompareValuePairs("multica_agent.test", tfjsonpath.New("invocation_targets").AtSliceIndex(0).AtMapKey("id"), "data.multica_workspace_member.owner", tfjsonpath.New("user_id"), compare.ValuesSame()),
	)
	settingVisibility.Check(t, plancheck.ExpectResourceAction("multica_agent.test", plancheck.ResourceActionUpdate))
	visibilitySet.Check(t,
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("permission_mode"), knownvalue.StringExact("private")),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets"), knownvalue.Null()),
	)
	// No destroy assertion: the API archives an agent and never deletes it.
}

// setAgentPermission lets only the given member invoke the agent, set
// outside Terraform as a user would in the UI.
func setAgentPermission(t *testing.T, agentID, memberID string) {
	t.Helper()
	multicaClient := requireAcceptanceClient(t)
	permission := client.PublicPermission(client.MemberTarget(client.MemberID(memberID)))
	request := client.UpdateAgentRequest{Permission: &permission}
	if _, err := multicaClient.Agents.Update(t.Context(), client.AgentID(agentID), request); err != nil {
		t.Fatalf("Agents.Update() error = %v", err)
	}
}
