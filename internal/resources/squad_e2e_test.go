package resources_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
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
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("multica_squad.test", "id"),
				resource.TestCheckResourceAttr("multica_squad.test", "handoff_mode", "direct"),
				resource.TestCheckResourceAttr("multica_squad.test", "members.#", "1"),
				resource.TestCheckResourceAttr("multica_squad.test", "members.0.role", "reviewer"),
			),
		},
		{
			// Swapping the leader: the old leader stays a member as configured.
			Config: squadConfig(runtimeID, name, "two", true),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPair("multica_squad.test", "leader_id", "multica_agent.two", "id"),
				resource.TestCheckResourceAttrPair("multica_squad.test", "members.0.id", "multica_agent.one", "id"),
			),
		},
		{
			ResourceName:      "multica_squad.test",
			ImportState:       true,
			ImportStateVerify: true,
		},
		{
			// Dropping the member removes it from the squad.
			Config: squadConfig(runtimeID, name, "two", false),
			Check:  resource.TestCheckResourceAttr("multica_squad.test", "members.#", "0"),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch.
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

func TestAccSquad_SetChangeClearAvatar_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-squad-avatar-%d", os.Getpid())
	steps := []resource.TestStep{
		{
			Config: squadWithAvatar(runtimeID, name, blackPixelPNG),
			Check:  resource.TestCheckResourceAttrPair("multica_squad.test", "avatar_url", "multica_file.avatar", "url"),
		},
		{
			// New content uploads a new file and points the squad at it.
			Config: squadWithAvatar(runtimeID, name, whitePixelPNG),
			Check:  resource.TestCheckResourceAttrPair("multica_squad.test", "avatar_url", "multica_file.avatar", "url"),
		},
		{
			// Removing avatar_url clears the avatar.
			Config: squadWithAvatar(runtimeID, name, ""),
			Check:  resource.TestCheckNoResourceAttr("multica_squad.test", "avatar_url"),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch,
	// and a plan after each step that was not empty.
}
