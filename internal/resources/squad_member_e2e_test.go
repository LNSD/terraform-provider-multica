package resources_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// squadMemberParents declares three agents and a squad led by agent one,
// its members unmanaged.
func squadMemberParents(runtimeID, name string) string {
	return fmt.Sprintf(`
resource "multica_agent" "one" {
  name       = "%[2]s-one"
  runtime_id = %[1]q
}

resource "multica_agent" "two" {
  name       = "%[2]s-two"
  runtime_id = %[1]q
}

resource "multica_agent" "three" {
  name       = "%[2]s-three"
  runtime_id = %[1]q
}

resource "multica_squad" "test" {
  name      = %[2]q
  leader_id = multica_agent.one.id
}
`, runtimeID, name)
}

// squadMemberConfig adds agent member to the squad. role is the attribute's
// HCL value, or "null".
func squadMemberConfig(runtimeID, name, member, role string) string {
	return squadMemberParents(runtimeID, name) + fmt.Sprintf(`
resource "multica_squad_member" "test" {
  squad_id    = multica_squad.test.id
  member_type = "agent"
  member_id   = multica_agent.%s.id
  role        = %s
}
`, member, role)
}

func TestAccSquadMember_AddRoleImport_KeepsOtherMembers(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-squad-member-%d", os.Getpid())
	var squadID, memberID string
	steps := []resource.TestStep{
		{
			Config: squadMemberConfig(runtimeID, name, "two", `"reviewer"`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_squad_member.test", tfjsonpath.New("squad_id"), captureString{into: &squadID}),
				statecheck.ExpectKnownValue("multica_squad_member.test", tfjsonpath.New("member_id"), captureString{into: &memberID}),
				statecheck.ExpectKnownValue("multica_squad_member.test", tfjsonpath.New("role"), knownvalue.StringExact("reviewer")),
			},
		},
		{
			// Agent three joins in the UI; this membership leaves it alone.
			PreConfig: func() { addSquadMemberOutsideTerraform(t, squadID, name+"-three") },
			Config:    squadMemberConfig(runtimeID, name, "two", `"critic"`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_squad_member.test", tfjsonpath.New("role"), knownvalue.StringExact("critic")),
				expectSquadMemberCount{want: 3},
			},
		},
		{
			// A role written in Multica is kept while role is unset.
			PreConfig: func() { setSquadMemberRole(t, squadID, memberID, "written in the UI") },
			Config:    squadMemberConfig(runtimeID, name, "two", "null"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_squad_member.test", tfjsonpath.New("role"), knownvalue.StringExact("written in the UI")),
			},
		},
		{
			ResourceName:                         "multica_squad_member.test",
			ImportState:                          true,
			ImportStateVerify:                    true,
			ImportStateIdFunc:                    squadMemberImportID,
			ImportStateVerifyIdentifierAttribute: "member_id",
		},
		{
			ResourceName:    "multica_squad_member.test",
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
		},
		queryFinds("multica_squad_member", map[string]knownvalue.Check{
			"squad_id":    expectCaptured{from: &squadID},
			"member_type": knownvalue.StringExact("agent"),
			"member_id":   expectCaptured{from: &memberID},
		}),
		{
			// Destroying the membership removes only agent two: the leader
			// and agent three stay.
			Config:            squadMemberParents(runtimeID, name),
			ConfigStateChecks: []statecheck.StateCheck{expectSquadMemberCount{want: 2}},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's checks and failed t on a mismatch.
}

func TestAccSquadMember_Leader_FailsPlan(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-squad-member-leader-%d", os.Getpid())
	steps := []resource.TestStep{
		{Config: squadMemberParents(runtimeID, name)},
		{
			Config:      squadMemberConfig(runtimeID, name, "one", "null"),
			ExpectError: regexp.MustCompile(`Squad leader declared as a member`),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step and failed t on a mismatch.
}

// addSquadMemberOutsideTerraform adds the agent called agentName to the
// squad, as a user would in the UI.
func addSquadMemberOutsideTerraform(t *testing.T, squadID, agentName string) {
	t.Helper()
	multicaClient, err := acceptanceClient()
	if err != nil {
		t.Fatal(err)
	}
	agents, err := multicaClient.Agents.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, agent := range agents {
		if agent.Name == agentName {
			member := client.SquadMember{MemberType: client.SquadMemberAgent, MemberID: string(agent.ID)}
			if err := multicaClient.Squads.AddMember(t.Context(), client.SquadID(squadID), member); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("no agent named %q", agentName)
}

// setSquadMemberRole sets an agent member's role outside Terraform.
func setSquadMemberRole(t *testing.T, squadID, agentID, role string) {
	t.Helper()
	multicaClient, err := acceptanceClient()
	if err != nil {
		t.Fatal(err)
	}
	member := client.SquadMember{MemberType: client.SquadMemberAgent, MemberID: agentID, Role: role}
	if err := multicaClient.Squads.UpdateMemberRole(t.Context(), client.SquadID(squadID), member); err != nil {
		t.Fatal(err)
	}
}

// expectSquadMemberCount is a statecheck.StateCheck that fails unless
// multica_squad.test has want members, the leader included.
type expectSquadMemberCount struct{ want int }

// CheckState lists the squad's members in Multica.
func (c expectSquadMemberCount) CheckState(ctx context.Context, req statecheck.CheckStateRequest, resp *statecheck.CheckStateResponse) {
	var squadID string
	for _, r := range req.State.Values.RootModule.Resources {
		if r.Address == "multica_squad.test" {
			squadID, _ = r.AttributeValues["id"].(string)
		}
	}
	multicaClient, err := acceptanceClient()
	if err != nil {
		resp.Error = err
		return
	}
	members, err := multicaClient.Squads.ListMembers(ctx, client.SquadID(squadID))
	if err != nil {
		resp.Error = err
		return
	}
	if len(members) != c.want {
		resp.Error = fmt.Errorf("squad %s has %d members, want %d: %v", squadID, len(members), c.want, members)
	}
}

// squadMemberImportID is the import ID of multica_squad_member.test.
func squadMemberImportID(s *terraform.State) (string, error) {
	rs, ok := s.RootModule().Resources["multica_squad_member.test"]
	if !ok {
		return "", fmt.Errorf("multica_squad_member.test not in state")
	}
	attrs := rs.Primary.Attributes
	return attrs["squad_id"] + "/" + attrs["member_type"] + "/" + attrs["member_id"], nil
}
