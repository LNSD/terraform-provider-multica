package resources_test

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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
	name := testName("qa")
	created := multicatest.NewState("created")
	updating := multicatest.NewPlan("updating")
	updated := multicatest.NewState("updated")
	// The update hands the action to a second agent.
	updatedConfig := strings.Replace(quickActionConfig(runtimeID, name, `"Summarize this issue."`, `
  description = ""
  status      = "archived"`), "multica_agent.test.id", "multica_agent.other.id", 1) + fmt.Sprintf(`
resource "multica_agent" "other" {
  name               = %q
  runtime_id         = %q
  invocation_targets = [{ type = "workspace" }]
}
`, name+"-other", runtimeID)
	steps := []resource.TestStep{
		{
			Config:            quickActionConfig(runtimeID, name, heredocPrompt, `description = "Ask for a review"`),
			ConfigStateChecks: []statecheck.StateCheck{created.Record()},
		},
		{
			// Clearing the description, archiving, a new prompt and a new
			// assignee are an update in place. The prompt has no final
			// newline, so an import reads it back as configured.
			Config:            updatedConfig,
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{updating.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{updated.Record()},
		},
		{ResourceName: "multica_quick_action.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_quick_action.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t,
		statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("visibility"), knownvalue.StringExact("public")),
		statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("status"), knownvalue.StringExact("active")),
		statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("description"), knownvalue.StringExact("Ask for a review")),
	)
	updating.Check(t, plancheck.ExpectResourceAction("multica_quick_action.test", plancheck.ResourceActionUpdate))
	updated.Check(t,
		statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("description"), knownvalue.StringExact("")),
		statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("status"), knownvalue.StringExact("archived")),
		statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("prompt"), knownvalue.StringExact("Summarize this issue.")),
		statecheck.CompareValuePairs("multica_quick_action.test", tfjsonpath.New("assignee_id"), "multica_agent.other", tfjsonpath.New("id"), compare.ValuesSame()),
	)
	assertDestroyed(t, updated, "multica_quick_action", getQuickAction)
}

func TestAccQuickAction_DeletedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := testName("qa-deleted")
	vanished := newRecreation("multica_quick_action.test")
	steps := vanished.steps(t, quickActionConfig(runtimeID, name, heredocPrompt, ""),
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.QuickActions.Delete(ctx, client.QuickActionID(attribute("id")))
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	vanished.assertRecreated(t)
	assertDestroyed(t, vanished.recreated, "multica_quick_action", getQuickAction)
}

func TestAccQuickAction_PrivateArchivedAtCreate_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := testName("qa-private")
	config := quickActionConfig(runtimeID, name, heredocPrompt, `
  visibility = "private"
  status     = "archived"`)
	created := multicatest.NewState("created")
	steps := []resource.TestStep{{Config: config, ConfigStateChecks: []statecheck.StateCheck{created.Record()}}}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t,
		statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
		statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("status"), knownvalue.StringExact("archived")),
	)
	assertDestroyed(t, created, "multica_quick_action", getQuickAction)
}

func TestAccQuickAction_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := testName("qa-ui")
	// editInMultica archives the action, makes it private and describes it,
	// as a user would in the app.
	var actionID string
	editInMultica := func() {
		multicaClient := requireAcceptanceClient(t)
		_, err := multicaClient.QuickActions.Update(t.Context(), client.QuickActionID(actionID), client.UpdateQuickActionRequest{
			Description: new("Set in Multica"),
			Visibility:  new(client.QuickActionPrivate),
			Status:      new(client.QuickActionArchived),
		})
		if err != nil {
			t.Fatalf("QuickActions.Update() error = %v", err)
		}
	}
	edited := multicatest.NewPlan("edited")
	renaming := multicatest.NewPlan("renaming")
	renamed := multicatest.NewState("renamed")
	steps := []resource.TestStep{
		{
			Config: quickActionConfig(runtimeID, name, heredocPrompt, ""),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("id"), captureString{&actionID}),
			},
		},
		{
			PreConfig:        editInMultica,
			Config:           quickActionConfig(runtimeID, name, heredocPrompt, ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{edited.Record()}},
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			Config:            quickActionConfig(runtimeID, name+"-renamed", heredocPrompt, ""),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{renaming.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{renamed.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	edited.Check(t, plancheck.ExpectEmptyPlan())
	renaming.Check(t, plancheck.ExpectResourceAction("multica_quick_action.test", plancheck.ResourceActionUpdate))
	renamed.Check(t,
		statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("description"), knownvalue.StringExact("Set in Multica")),
		statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
		statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("status"), knownvalue.StringExact("archived")),
	)
	assertDestroyed(t, renamed, "multica_quick_action", getQuickAction)
}

// getQuickAction is the lookup assertDestroyed runs for multica_quick_action.
// An action the client cannot find is reported as a 404.
func getQuickAction(ctx context.Context, c *client.Client, id string) error {
	_, err := c.QuickActions.Get(ctx, client.QuickActionID(id))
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
	var failed multicatest.Errors
	steps := []resource.TestStep{{Config: config, PlanOnly: true}}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the plan fails, so the test creates nothing.
	failed.Match(t, regexp.MustCompile("Template variable in quick action prompt"))
}

func TestAccQuickAction_Query_FindsAction(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := testName("qa-query")
	var id string
	created := multicatest.NewState("created")
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: quickActionConfig(runtimeID, name, heredocPrompt, ""),
			ConfigStateChecks: []statecheck.StateCheck{
				created.Record(),
				statecheck.ExpectKnownValue("multica_quick_action.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryStep("multica_quick_action", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t, expectFinds("multica_quick_action", idOf(&id))...)
	assertDestroyed(t, created, "multica_quick_action", getQuickAction)
}
