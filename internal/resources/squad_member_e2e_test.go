package resources_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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
	name := testName("squad-member")
	var squadID, memberID string
	created := multicatest.NewState("created")
	roleChanged := multicatest.NewState("role changed")
	membersAfterJoin := multicatest.NewSnapshot[int]("role changed")
	roleUnset := multicatest.NewState("role unset")
	membersAfterRemoval := multicatest.NewSnapshot[int]("membership removed")
	steps := []resource.TestStep{
		{
			Config: squadMemberConfig(runtimeID, name, "two", `"reviewer"`),
			ConfigStateChecks: []statecheck.StateCheck{
				created.Record(),
				statecheck.ExpectKnownValue("multica_squad_member.test", tfjsonpath.New("squad_id"), captureString{into: &squadID}),
				statecheck.ExpectKnownValue("multica_squad_member.test", tfjsonpath.New("member_id"), captureString{into: &memberID}),
			},
		},
		{
			// Agent three joins in the UI; this membership leaves it alone.
			PreConfig:         func() { addSquadMemberOutsideTerraform(t, squadID, name+"-three") },
			Config:            squadMemberConfig(runtimeID, name, "two", `"critic"`),
			ConfigStateChecks: []statecheck.StateCheck{roleChanged.Record(), membersAfterJoin.Record(readSquadMemberCount)},
		},
		{
			// A role written in Multica is kept while role is unset.
			PreConfig:         func() { setSquadMemberRole(t, squadID, memberID, "written in the UI") },
			Config:            squadMemberConfig(runtimeID, name, "two", "null"),
			ConfigStateChecks: []statecheck.StateCheck{roleUnset.Record()},
		},
		{
			ResourceName:                         "multica_squad_member.test",
			ImportState:                          true,
			ImportStateVerify:                    true,
			ImportStateIdFunc:                    importID("multica_squad_member.test", "squad_id", "member_type", "member_id"),
			ImportStateVerifyIdentifierAttribute: "member_id",
		},
		{ResourceName: "multica_squad_member.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
		{
			// Destroying the membership removes only agent two: the leader
			// and agent three stay.
			Config:            squadMemberParents(runtimeID, name),
			ConfigStateChecks: []statecheck.StateCheck{membersAfterRemoval.Record(readSquadMemberCount)},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives a squad and an agent and never deletes them.
	created.Check(t, statecheck.ExpectKnownValue("multica_squad_member.test", tfjsonpath.New("role"), knownvalue.StringExact("reviewer")))
	roleChanged.Check(t, statecheck.ExpectKnownValue("multica_squad_member.test", tfjsonpath.New("role"), knownvalue.StringExact("critic")))
	assertSquadMemberCount(t, membersAfterJoin, 3)
	roleUnset.Check(t, statecheck.ExpectKnownValue("multica_squad_member.test", tfjsonpath.New("role"), knownvalue.StringExact("written in the UI")))
	assertSquadMemberCount(t, membersAfterRemoval, 2)
}

func TestAccSquadMember_RemovedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := testName("squad-member-removed")
	vanished := newRecreation("multica_squad_member.test")
	steps := vanished.steps(t, squadMemberConfig(runtimeID, name, "two", `"reviewer"`),
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			key := client.SquadMemberKey{MemberType: client.SquadMemberAgent, MemberID: attribute("member_id")}
			return c.Squads.RemoveMember(ctx, client.SquadID(attribute("squad_id")), key)
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives a squad and an agent and never deletes them.
	vanished.assertRecreated(t)
}

func TestAccSquadMember_Leader_FailsPlan(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := testName("squad-member-leader")
	var failed multicatest.Errors
	steps := []resource.TestStep{
		{Config: squadMemberParents(runtimeID, name)},
		{Config: squadMemberConfig(runtimeID, name, "one", "null")},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives a squad and an agent and never deletes them.
	failed.Match(t, regexp.MustCompile(`Squad leader declared as a member`))
}

func TestAccSquadMember_Query_FindsMember(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := testName("squad-member-query")
	var squadID, memberID string
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: squadMemberConfig(runtimeID, name, "two", `"reviewer"`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_squad_member.test", tfjsonpath.New("squad_id"), captureString{into: &squadID}),
				statecheck.ExpectKnownValue("multica_squad_member.test", tfjsonpath.New("member_id"), captureString{into: &memberID}),
			},
		},
		queryStep("multica_squad_member", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives a squad and an agent and never deletes them.
	listed.Check(t, expectFinds("multica_squad_member", map[string]knownvalue.Check{
		"squad_id":    expectCaptured{from: &squadID},
		"member_type": knownvalue.StringExact("agent"),
		"member_id":   expectCaptured{from: &memberID},
	})...)
}

// addSquadMemberOutsideTerraform adds the agent called agentName to the
// squad, as a user would in the UI.
func addSquadMemberOutsideTerraform(t *testing.T, squadID, agentName string) {
	t.Helper()
	multicaClient := requireAcceptanceClient(t)
	agents, err := multicaClient.Agents.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, agent := range agents {
		if agent.Name == agentName {
			key := client.SquadMemberKey{MemberType: client.SquadMemberAgent, MemberID: string(agent.ID)}
			member := client.SquadMember{SquadMemberKey: key}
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
	multicaClient := requireAcceptanceClient(t)
	key := client.SquadMemberKey{MemberType: client.SquadMemberAgent, MemberID: agentID}
	member := client.SquadMember{SquadMemberKey: key, Role: role}
	if err := multicaClient.Squads.UpdateMemberRole(t.Context(), client.SquadID(squadID), member); err != nil {
		t.Fatal(err)
	}
}

// readSquadMemberCount lists the members of multica_squad.test in Multica,
// the leader included, and returns their count.
func readSquadMemberCount(ctx context.Context, state *tfjson.State) (int, error) {
	squadID, err := multicatest.StateID(state, "multica_squad.test")
	if err != nil {
		return 0, err
	}
	multicaClient, err := acceptanceClient()
	if err != nil {
		return 0, err
	}
	members, err := multicaClient.Squads.ListMembers(ctx, client.SquadID(squadID))
	return len(members), err
}

// assertSquadMemberCount fails t unless the recorded count is want.
func assertSquadMemberCount(t *testing.T, recorded *multicatest.Snapshot[int], want int) {
	t.Helper()
	if count, ok := recorded.Object(t); ok && count != want {
		t.Errorf("%s: squad has %d members, want %d", recorded.Step(), count, want)
	}
}
