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
