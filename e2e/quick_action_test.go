//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
)

// quickActionConfig is a public quick action calling an agent every member
// may invoke. The prompt is a heredoc; Multica stores it without the final
// newline.
func quickActionConfig(name, status string) string {
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name               = "e2e-quick-action-agent"
  runtime_id         = %q
  invocation_targets = [{ type = "workspace" }]
}

resource "multica_quick_action" "test" {
  name          = %q
  assignee_type = "agent"
  assignee_id   = multica_agent.test.id
  status        = %q
  prompt        = <<-EOT
    Review this issue.
  EOT
}
`, os.Getenv(e2eRuntimeEnv), name, status)
}

func expectQuickAction(name, status string) func(multicacli.QuickAction) []testlib.Field {
	return func(action multicacli.QuickAction) []testlib.Field {
		return []testlib.Field{
			{Name: "name", Got: action.Name, Want: name},
			{Name: "assignee_type", Got: action.AssigneeType, Want: "agent"},
			{Name: "prompt", Got: action.Prompt, Want: "Review this issue."},
			{Name: "visibility", Got: action.Visibility, Want: "public"},
			{Name: "status", Got: action.Status, Want: status},
		}
	}
}

func TestQuickAction_CreateUpdateDestroy_ServerMatchesConfig(t *testing.T) {
	//* Given
	cli := newCLI(t)
	steps := []resource.TestStep{
		{
			Config: quickActionConfig("e2e-qa", "active"),
			Check:  testlib.CheckServerState("multica_quick_action.test", cli.QuickActionGet, expectQuickAction("e2e-qa", "active")),
		},
		{
			Config: quickActionConfig("e2e-qa-renamed", "archived"),
			// An update in place, so the provider's Update changed the server.
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_quick_action.test", plancheck.ResourceActionUpdate),
				},
			},
			Check: testlib.CheckServerState("multica_quick_action.test", cli.QuickActionGet, expectQuickAction("e2e-qa-renamed", "archived")),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
		CheckDestroy:             testlib.CheckDestroyed("multica_quick_action", cli.QuickActionGet),
	})

	//* Then
	// resource.Test has run every step's Check and CheckDestroy, and failed t
	// on a mismatch.
}
