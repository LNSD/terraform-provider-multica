package resources_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("squad")
	created := multicatest.NewState("created")
	swapped := multicatest.NewState("swapped")
	dropped := multicatest.NewState("dropped")
	steps := []resource.TestStep{
		{Config: squadConfig(runtimeID, name, "one", true), ConfigStateChecks: []statecheck.StateCheck{created.Record()}},
		{
			// Swapping the leader: the old leader stays a member as configured.
			Config:            squadConfig(runtimeID, name, "two", true),
			ConfigStateChecks: []statecheck.StateCheck{swapped.Record()},
		},
		{ResourceName: "multica_squad.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_squad.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
		{
			// Dropping the member removes it from the squad.
			Config:            squadConfig(runtimeID, name, "two", false),
			ConfigStateChecks: []statecheck.StateCheck{dropped.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives a squad and never deletes it.
	created.Check(t,
		statecheck.ExpectKnownValue("multica_squad.test", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("multica_squad.test", tfjsonpath.New("handoff_mode"), knownvalue.StringExact("direct")),
		statecheck.ExpectKnownValue("multica_squad.test", tfjsonpath.New("members"), knownvalue.ListSizeExact(1)),
		statecheck.ExpectKnownValue("multica_squad.test", tfjsonpath.New("members").AtSliceIndex(0).AtMapKey("role"), knownvalue.StringExact("reviewer")),
	)
	swapped.Check(t,
		statecheck.CompareValuePairs("multica_squad.test", tfjsonpath.New("leader_id"), "multica_agent.two", tfjsonpath.New("id"), compare.ValuesSame()),
		statecheck.CompareValuePairs("multica_squad.test", tfjsonpath.New("members").AtSliceIndex(0).AtMapKey("id"), "multica_agent.one", tfjsonpath.New("id"), compare.ValuesSame()),
	)
	dropped.Check(t, statecheck.ExpectKnownValue("multica_squad.test", tfjsonpath.New("members"), knownvalue.ListSizeExact(0)))
	assertSameID(t, "multica_squad.test", created, swapped, dropped)
}

func TestAccSquad_ArchivedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("squad-archived")
	vanished := newRecreation("multica_squad.test")
	steps := vanished.steps(t, squadConfig(runtimeID, name, "one", true),
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.Squads.Delete(ctx, client.SquadID(attribute("id")))
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives a squad and never deletes it.
	vanished.assertRecreated(t)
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
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("squad-avatar")
	set := multicatest.NewState("set")
	changed := multicatest.NewState("changed")
	unset := multicatest.NewState("unset")
	steps := []resource.TestStep{
		{Config: squadWithAvatar(runtimeID, name, blackPixelPNG), ConfigStateChecks: []statecheck.StateCheck{set.Record()}},
		{
			// New content uploads a new file and points the squad at it.
			Config:            squadWithAvatar(runtimeID, name, whitePixelPNG),
			ConfigStateChecks: []statecheck.StateCheck{changed.Record()},
		},
		{
			// Removing avatar_url stops managing it: it leaves state and the
			// server keeps the picture.
			Config:            squadWithAvatar(runtimeID, name, ""),
			ConfigStateChecks: []statecheck.StateCheck{unset.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives a squad and never deletes it.
	set.Check(t, statecheck.CompareValuePairs("multica_squad.test", tfjsonpath.New("avatar_url"), "multica_file.avatar", tfjsonpath.New("url"), compare.ValuesSame()))
	changed.Check(t, statecheck.CompareValuePairs("multica_squad.test", tfjsonpath.New("avatar_url"), "multica_file.avatar", tfjsonpath.New("url"), compare.ValuesSame()))
	unset.Check(t, statecheck.ExpectKnownValue("multica_squad.test", tfjsonpath.New("avatar_url"), knownvalue.Null()))
	assertSameID(t, "multica_squad.test", set, changed, unset)
}

// TestAccSquad_HandoffModeOnMinimumServer_FailsPlan runs only against a
// server older than handoff_mode (the acceptance job's minimum-server run):
// setting it fails the plan, and leaving it unset applies with no drift.
// The acceptance job selects the tests for that run with -run MinimumServer,
// so the name must contain MinimumServer.
func TestAccSquad_HandoffModeOnMinimumServer_FailsPlan(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	if multicatest.AcceptanceRun() {
		multicaClient := requireAcceptanceClient(t)
		if err := multicaClient.ServerConfig.LoadVersion(t.Context()); err != nil {
			t.Fatal(err)
		}
		if multicaClient.Supports(client.SquadHandoffModeSince) {
			t.Skipf("the server (%q) has handoff_mode", multicaClient.ServerVersion())
		}
	}
	name := multicatest.Name("squad-old")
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
	var failed multicatest.Errors
	unset := multicatest.NewState("unset")
	steps := []resource.TestStep{
		{Config: withMode},
		{
			// Unset, it reads back as leader, with no drift.
			Config:            squadWithAvatar(runtimeID, name, ""),
			ConfigStateChecks: []statecheck.StateCheck{unset.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives a squad and an agent and never deletes them.
	failed.Match(t, regexp.MustCompile(`handoff_mode needs Multica v0\.13\.0 or later`))
	unset.Check(t, statecheck.ExpectKnownValue("multica_squad.test", tfjsonpath.New("handoff_mode"), knownvalue.StringExact("leader")))
}

func TestAccSquad_Query_ListsLiveAndOmitsArchived(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("squad-query")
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
	listed := multicatest.NewQuery("listed")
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
		queryStep("multica_squad", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives a squad and never deletes it.
	listed.Check(t, expectFinds("multica_squad", idOf(&keptID), idOf(&archivedID))...)
}
