package resources_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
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
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("files"), knownvalue.MapSizeExact(2)),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("skill_ids"), knownvalue.ListSizeExact(1)),
			},
		},
		{
			Config: skillConfig(runtimeID, name, `{ "a.md" = "a2" }`, `[]`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("files"), knownvalue.MapSizeExact(1)),
				statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("files").AtMapKey("a.md"), knownvalue.StringExact("a2")),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("skill_ids"), knownvalue.ListSizeExact(0)),
			},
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
		CheckDestroy:             checkDestroyed(t, "multica_skill", getSkill),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

// getSkill is the lookup checkDestroyed runs for multica_skill.
func getSkill(ctx context.Context, c *client.Client, id string) error {
	_, err := c.Skills.Get(ctx, client.SkillID(id))
	return err
}
