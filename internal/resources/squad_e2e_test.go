package resources_test

import (
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// squadConfig declares two agents and a squad led by leader, the other
// agent a member when withMember is set.
func squadConfig(runtimeID, name, leader string, withMember bool) string {
	members := "[]"
	if withMember {
		other := map[string]string{"one": "two", "two": "one"}[leader]
		members = fmt.Sprintf(`[{ type = "agent", id = multica_agent.%s.id, role = "reviewer" }]`, other)
	}
	return fmt.Sprintf(`
resource "multica_agent" "one" {
  name       = "%[2]s-one"
  runtime_id = %[1]q
}

resource "multica_agent" "two" {
  name       = "%[2]s-two"
  runtime_id = %[1]q
}

resource "multica_squad" "test" {
  name         = %[2]q
  instructions = "terraform acceptance test"
  handoff_mode = "direct"
  leader_id    = multica_agent.%[3]s.id
  members      = %[4]s
}
`, runtimeID, name, leader, members)
}

func TestAccSquad_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-squad-%d", os.Getpid())
	steps := []resource.TestStep{
		{
			Config: squadConfig(runtimeID, name, "one", true),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_squad.test", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_squad.test", tfjsonpath.New("handoff_mode"), knownvalue.StringExact("direct")),
				statecheck.ExpectKnownValue("multica_squad.test", tfjsonpath.New("members"), knownvalue.ListSizeExact(1)),
				statecheck.ExpectKnownValue("multica_squad.test", tfjsonpath.New("members").AtSliceIndex(0).AtMapKey("role"), knownvalue.StringExact("reviewer")),
			},
		},
		{
			// Swapping the leader: the old leader stays a member as configured.
			Config: squadConfig(runtimeID, name, "two", true),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.CompareValuePairs("multica_squad.test", tfjsonpath.New("leader_id"), "multica_agent.two", tfjsonpath.New("id"), compare.ValuesSame()),
				statecheck.CompareValuePairs("multica_squad.test", tfjsonpath.New("members").AtSliceIndex(0).AtMapKey("id"), "multica_agent.one", tfjsonpath.New("id"), compare.ValuesSame()),
			},
		},
		{
			ResourceName:      "multica_squad.test",
			ImportState:       true,
			ImportStateVerify: true,
		},
		{
			ResourceName:    "multica_squad.test",
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
		},
		{
			// Dropping the member removes it from the squad.
			Config:            squadConfig(runtimeID, name, "two", false),
			ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectKnownValue("multica_squad.test", tfjsonpath.New("members"), knownvalue.ListSizeExact(0))},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the API archives a squad and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

// squadWithAvatar declares a squad led by a new agent, its avatar the
// upload of contentBase64, or no avatar when contentBase64 is empty.
func squadWithAvatar(runtimeID, name, contentBase64 string) string {
	avatar, avatarLine := "", ""
	if contentBase64 != "" {
		avatar = fmt.Sprintf(`
resource "multica_file" "avatar" {
  filename       = "avatar.png"
  content_base64 = %q
}
`, contentBase64)
		avatarLine = "avatar_url = multica_file.avatar.url"
	}
	return fmt.Sprintf(`
resource "multica_agent" "leader" {
  name       = "%[2]s-leader"
  runtime_id = %[1]q
}
%[3]s
resource "multica_squad" "test" {
  name      = %[2]q
  leader_id = multica_agent.leader.id
  %[4]s
}
`, runtimeID, name, avatar, avatarLine)
}

func TestAccSquad_SetChangeUnsetAvatar_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-squad-avatar-%d", os.Getpid())
	steps := []resource.TestStep{
		{
			Config:            squadWithAvatar(runtimeID, name, blackPixelPNG),
			ConfigStateChecks: []statecheck.StateCheck{statecheck.CompareValuePairs("multica_squad.test", tfjsonpath.New("avatar_url"), "multica_file.avatar", tfjsonpath.New("url"), compare.ValuesSame())},
		},
		{
			// New content uploads a new file and points the squad at it.
			Config:            squadWithAvatar(runtimeID, name, whitePixelPNG),
			ConfigStateChecks: []statecheck.StateCheck{statecheck.CompareValuePairs("multica_squad.test", tfjsonpath.New("avatar_url"), "multica_file.avatar", tfjsonpath.New("url"), compare.ValuesSame())},
		},
		{
			// Removing avatar_url stops managing it: it leaves state and the
			// server keeps the picture.
			Config:            squadWithAvatar(runtimeID, name, ""),
			ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectKnownValue("multica_squad.test", tfjsonpath.New("avatar_url"), knownvalue.Null())},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the API archives a squad and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch,
	// and a plan after each step that was not empty.
}

// TestAccSquad_HandoffModeOnMinimumServer_FailsPlan runs only against a
// server older than handoff_mode (the acceptance job's minimum-server run):
// setting it fails the plan, and leaving it unset applies with no drift.
// The acceptance job selects the tests for that run with -run MinimumServer,
// so the name must contain MinimumServer.
func TestAccSquad_HandoffModeOnMinimumServer_FailsPlan(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	if os.Getenv("TF_ACC") != "" {
		multicaClient, err := acceptanceClient()
		if err != nil {
			t.Fatal(err)
		}
		if err := multicaClient.LoadServerVersion(t.Context()); err != nil {
			t.Fatal(err)
		}
		if multicaClient.Supports(client.SquadHandoffModeSince) {
			t.Skipf("the server (%q) has handoff_mode", multicaClient.ServerVersion())
		}
	}
	name := fmt.Sprintf("tf-acc-squad-old-%d", os.Getpid())
	withMode := fmt.Sprintf(`
resource "multica_agent" "leader" {
  name       = "%[2]s-leader"
  runtime_id = %[1]q
}

resource "multica_squad" "test" {
  name         = %[2]q
  leader_id    = multica_agent.leader.id
  handoff_mode = "leader"
}
`, runtimeID, name)
	steps := []resource.TestStep{
		{
			Config:      withMode,
			ExpectError: regexp.MustCompile(`handoff_mode needs Multica v0\.13\.0 or later`),
		},
		{
			// Unset, it reads back as leader, with no drift.
			Config: squadWithAvatar(runtimeID, name, ""),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_squad.test", tfjsonpath.New("handoff_mode"), knownvalue.StringExact("leader")),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has failed t unless the first plan failed and the second converged.
}

func TestAccSquad_Query_ListsLiveAndOmitsArchived(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-squad-query-%d", os.Getpid())
	kept := fmt.Sprintf(`
resource "multica_agent" "leader" {
  name       = "%[2]s-leader"
  runtime_id = %[1]q
}

resource "multica_squad" "kept" {
  name      = "%[2]s-kept"
  leader_id = multica_agent.leader.id
}
`, runtimeID, name)
	archived := fmt.Sprintf(`
resource "multica_squad" "archived" {
  name      = "%[2]s-archived"
  leader_id = multica_agent.leader.id
}
`, runtimeID, name)
	var keptID, archivedID string
	steps := []resource.TestStep{
		{
			Config: kept + archived,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_squad.kept", tfjsonpath.New("id"), captureString{into: &keptID}),
				statecheck.ExpectKnownValue("multica_squad.archived", tfjsonpath.New("id"), captureString{into: &archivedID}),
			},
		},
		{
			// Destroying archived archives it on the server.
			Config: kept,
		},
		queryFinds("multica_squad", idOf(&keptID), idOf(&archivedID)),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: queryVersionChecks,
		// No CheckDestroy: the API archives a squad and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run the query checks and failed t on a mismatch.
}
