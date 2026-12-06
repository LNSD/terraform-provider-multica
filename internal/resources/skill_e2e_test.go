package resources_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func skillConfig(runtimeID, name, files, skillIDs string) string {
	return fmt.Sprintf(`
resource "multica_skill" "test" {
  name        = %[2]q
  description = "terraform acceptance test"
  content     = "# Test skill"
  files       = %[3]s
}

resource "multica_agent" "test" {
  name       = "%[2]s-agent"
  runtime_id = %[1]q
  skill_ids  = %[4]s
}
`, runtimeID, name, files, skillIDs)
}

func TestAccSkill_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-skill-%d", os.Getpid())
	steps := []resource.TestStep{
		{
			Config: skillConfig(runtimeID, name, `{ "a.md" = "a", "b.md" = "b" }`, `[multica_skill.test.id]`),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("multica_skill.test", "id"),
				resource.TestCheckResourceAttr("multica_skill.test", "files.%", "2"),
				resource.TestCheckResourceAttr("multica_agent.test", "skill_ids.#", "1"),
			),
		},
		{
			Config: skillConfig(runtimeID, name, `{ "a.md" = "a2" }`, `[]`),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("multica_skill.test", "files.%", "1"),
				resource.TestCheckResourceAttr("multica_skill.test", "files.a.md", "a2"),
				resource.TestCheckResourceAttr("multica_agent.test", "skill_ids.#", "0"),
			),
		},
		{
			ResourceName:      "multica_skill.test",
			ImportState:       true,
			ImportStateVerify: true,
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
