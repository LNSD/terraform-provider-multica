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
)

// envMemberEmail names the email of the user who owns the acceptance
// workspace, its only member.
const envMemberEmail = "MULTICA_TEST_MEMBER_EMAIL"

// requireMemberEmail returns the owner's email, failing an acceptance run
// that lacks it.
func requireMemberEmail(t *testing.T) string {
	t.Helper()
	email := os.Getenv(envMemberEmail)
	if email == "" && os.Getenv("TF_ACC") != "" {
		t.Fatalf("%s must be set for acceptance tests", envMemberEmail)
	}
	return email
}

// agentPermissionConfig is an agent with the given permission lines, next to
// a lookup of the workspace owner for member targets.
func agentPermissionConfig(runtimeID, name, email, description, permissionLines string) string {
	return fmt.Sprintf(`
data "multica_member" "owner" {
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
  invocation_targets = [{ type = "member", id = data.multica_member.owner.user_id }]`
)

// importStep imports multica_agent.test and compares it with the state.
var importStep = resource.TestStep{
	ResourceName:      "multica_agent.test",
	ImportState:       true,
	ImportStateVerify: true,
}

func TestAccAgent_PermissionModes_ConvergeAndImport(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	email := requireMemberEmail(t)
	name := fmt.Sprintf("tf-acc-agent-permission-%d", os.Getpid())
	config := func(permission string) string {
		return agentPermissionConfig(runtimeID, name, email, "permission", permission)
	}
	steps := []resource.TestStep{
		{
			Config: config(privatePermission),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("permission_mode"), knownvalue.StringExact("private")),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets"), knownvalue.ListSizeExact(0)),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
			},
		},
		importStep,
		{
			Config: config(workspacePermission),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("permission_mode"), knownvalue.StringExact("public_to")),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets"), knownvalue.ListSizeExact(1)),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets").AtSliceIndex(0).AtMapKey("type"), knownvalue.StringExact("workspace")),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets").AtSliceIndex(0).AtMapKey("id"), knownvalue.Null()),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("visibility"), knownvalue.StringExact("workspace")),
			},
		},
		importStep,
		{
			Config: config(memberPermission),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("permission_mode"), knownvalue.StringExact("public_to")),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets"), knownvalue.ListSizeExact(1)),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets").AtSliceIndex(0).AtMapKey("type"), knownvalue.StringExact("member")),
				statecheck.CompareValuePairs("multica_agent.test", tfjsonpath.New("invocation_targets").AtSliceIndex(0).AtMapKey("id"), "data.multica_member.owner", tfjsonpath.New("user_id"), compare.ValuesSame()),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
			},
		},
		importStep,
		{
			Config: config(privatePermission),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("permission_mode"), knownvalue.StringExact("private")),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets"), knownvalue.ListSizeExact(0)),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the API archives an agent and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

func TestAccAgent_UndeclaredPermission_KeepsAllowListSetOutsideTerraform(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	email := requireMemberEmail(t)
	name := fmt.Sprintf("tf-acc-agent-allow-list-%d", os.Getpid())
	var agentID, ownerID string
	steps := []resource.TestStep{
		{
			Config: agentPermissionConfig(runtimeID, name, email, "first", ""),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("id"), captureString{&agentID}),
				statecheck.ExpectKnownValue("data.multica_member.owner", tfjsonpath.New("user_id"), captureString{&ownerID}),
			},
		},
		{
			// A member allow-list set in the UI, then an unrelated change.
			PreConfig: func() { setAgentPermission(t, agentID, ownerID) },
			Config:    agentPermissionConfig(runtimeID, name, email, "second", ""),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("description"), knownvalue.StringExact("second")),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("permission_mode"), knownvalue.StringExact("public_to")),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets"), knownvalue.ListSizeExact(1)),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets").AtSliceIndex(0).AtMapKey("type"), knownvalue.StringExact("member")),
				statecheck.CompareValuePairs("multica_agent.test", tfjsonpath.New("invocation_targets").AtSliceIndex(0).AtMapKey("id"), "data.multica_member.owner", tfjsonpath.New("user_id"), compare.ValuesSame()),
			},
		},
		{
			// The allow-list reads back as visibility "private", yet setting
			// visibility "private" must plan the change that replaces it. The
			// deprecated attribute still applies.
			Config: agentPermissionConfig(runtimeID, name, email, "second", `visibility = "private"`),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_agent.test", plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("permission_mode"), knownvalue.StringExact("private")),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("invocation_targets"), knownvalue.ListSizeExact(0)),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the API archives an agent and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

// setAgentPermission lets only the given member invoke the agent, set
// outside Terraform as a user would in the UI.
func setAgentPermission(t *testing.T, agentID, memberID string) {
	t.Helper()
	multicaClient, err := client.New(client.Config{
		ServerURL:   os.Getenv("MULTICA_SERVER_URL"),
		Token:       os.Getenv("MULTICA_TOKEN"),
		WorkspaceID: client.WorkspaceID(os.Getenv("MULTICA_WORKSPACE")),
	})
	if err != nil {
		t.Fatalf("client.New() error = %v", err)
	}
	permission := client.PublicPermission(client.MemberTarget(client.MemberID(memberID)))
	request := client.UpdateAgentRequest{Permission: &permission}
	if _, err := multicaClient.Agents.Update(t.Context(), client.AgentID(agentID), request); err != nil {
		t.Fatalf("Agents.Update() error = %v", err)
	}
}
