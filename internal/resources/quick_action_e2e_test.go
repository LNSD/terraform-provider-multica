package resources_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// heredocPrompt ends in a newline, which Multica removes, so a second plan
// is empty only when the provider keeps the configured prompt.
const heredocPrompt = `<<-EOT
    Review this issue.
    Answer with APPROVE or CHANGES.
  EOT`

// quickActionConfig is a quick action calling an agent every member may
// invoke, as a public action needs.
func quickActionConfig(runtimeID, name, prompt, attributes string) string {
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name               = %[2]q
  runtime_id         = %[1]q
  invocation_targets = [{ type = "workspace" }]
}

resource "multica_quick_action" "test" {
  name          = %[2]q
  assignee_type = "agent"
  assignee_id   = multica_agent.test.id
  prompt        = %[3]s
  %[4]s
}
`, runtimeID, name, prompt, attributes)
}

func TestAccQuickAction_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-qa-%d", os.Getpid())
	steps := []resource.TestStep{
		{
			Config: quickActionConfig(runtimeID, name, heredocPrompt, `description = "Ask for a review"`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("visibility"), knownvalue.StringExact("public")),
				statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("status"), knownvalue.StringExact("active")),
				statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("description"), knownvalue.StringExact("Ask for a review")),
			},
		},
		{
			// Clearing the description, archiving and a new prompt are an
			// update in place. The prompt has no final newline, so an import
			// reads it back as configured.
			Config: quickActionConfig(runtimeID, name, `"Summarize this issue."`, `
  description = ""
  status      = "archived"`),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_quick_action.test", plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("description"), knownvalue.StringExact("")),
				statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("status"), knownvalue.StringExact("archived")),
				statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("prompt"), knownvalue.StringExact("Summarize this issue.")),
			},
		},
		{
			ResourceName:      "multica_quick_action.test",
			ImportState:       true,
			ImportStateVerify: true,
		},
		{
			ResourceName:    "multica_quick_action.test",
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkDestroyed(t, "multica_quick_action", getQuickAction),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's checks, and the empty plan after each
	// apply, and failed t on a mismatch.
}

func TestAccQuickAction_PrivateArchivedAtCreate_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-qa-private-%d", os.Getpid())
	config := quickActionConfig(runtimeID, name, heredocPrompt, `
  visibility = "private"
  status     = "archived"`)

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkDestroyed(t, "multica_quick_action", getQuickAction),
		Steps: []resource.TestStep{{
			Config: config,
			//* Then
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
				statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("status"), knownvalue.StringExact("archived")),
			},
		}},
	})
}

func TestAccQuickAction_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-qa-ui-%d", os.Getpid())
	// editInMultica archives the action, makes it private and describes it,
	// as a user would in the app.
	editInMultica := func(state *terraform.State) error {
		multicaClient, err := acceptanceClient()
		if err != nil {
			return err
		}
		id := client.QuickActionID(state.RootModule().Resources["multica_quick_action.test"].Primary.ID)
		_, err = multicaClient.QuickActions.Update(t.Context(), id, client.UpdateQuickActionRequest{
			Description: new("Set in Multica"),
			Visibility:  new(client.QuickActionPrivate),
			Status:      new(client.QuickActionArchived),
		})
		return err
	}
	keptInState := []statecheck.StateCheck{
		statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("description"), knownvalue.StringExact("Set in Multica")),
		statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
		statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("status"), knownvalue.StringExact("archived")),
	}
	steps := []resource.TestStep{
		{
			Config: quickActionConfig(runtimeID, name, heredocPrompt, ""),
			Check:  editInMultica,
		},
		{
			Config: quickActionConfig(runtimeID, name, heredocPrompt, ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			Config: quickActionConfig(runtimeID, name+"-renamed", heredocPrompt, ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_quick_action.test", plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: keptInState,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkDestroyed(t, "multica_quick_action", getQuickAction),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's checks and failed t on a mismatch.
}

// getQuickAction is the lookup checkDestroyed runs for multica_quick_action.
// An action the client cannot find is reported as a 404.
func getQuickAction(ctx context.Context, c *client.Client, id string) error {
	action, err := c.QuickActions.Get(ctx, client.QuickActionID(id))
	if err == nil && action == nil {
		return &client.APIError{StatusCode: http.StatusNotFound, Message: "quick action not in the list"}
	}
	return err
}

func TestAccQuickAction_TemplateVariableInPrompt_FailsThePlan(t *testing.T) {
	//* Given
	config := `
resource "multica_quick_action" "test" {
  name          = "templated"
  assignee_type = "agent"
  assignee_id   = "00000000-0000-0000-0000-000000000000"
  prompt        = "Summarize {{issue.title}}"
}
`

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{{
			Config:   config,
			PlanOnly: true,
			//* Then
			ExpectError: regexp.MustCompile("Template variable in quick action prompt"),
		}},
	})
}

func TestAccQuickAction_Query_FindsAction(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-qa-query-%d", os.Getpid())
	var id string
	steps := []resource.TestStep{
		{
			Config: quickActionConfig(runtimeID, name, heredocPrompt, ""),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryFinds("multica_quick_action", idOf(&id)),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		CheckDestroy:             checkDestroyed(t, "multica_quick_action", getQuickAction),
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run the query checks and failed t on a mismatch.
}
