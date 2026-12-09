package resources_test

import (
	"context"
	"fmt"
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

// labelAttachmentParents is an agent, a skill, and one label of each
// resource type, nothing attached.
func labelAttachmentParents(runtimeID, name string) string {
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name         = %[1]q
  instructions = "Do nothing."
  runtime_id   = %[2]q
}

resource "multica_skill" "test" {
  name    = %[1]q
  content = "# Test skill"
}

resource "multica_label" "agent" {
  resource_type = "agent"
  name          = %[1]q
  color         = "#22c55e"
}

resource "multica_label" "skill" {
  resource_type = "skill"
  name          = %[1]q
  color         = "#22c55e"
}
`, name, runtimeID)
}

// labelAttachmentConfig attaches each label to its object.
func labelAttachmentConfig(runtimeID, name string) string {
	return labelAttachmentParents(runtimeID, name) + `
resource "multica_agent_label" "test" {
  agent_id = multica_agent.test.id
  label_id = multica_label.agent.id
}

resource "multica_skill_label" "test" {
  skill_id = multica_skill.test.id
  label_id = multica_label.skill.id
}
`
}

func TestAccLabelAttachment_AttachImportDetach_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-lbl-%d", os.Getpid())
	steps := []resource.TestStep{
		{
			Config:            labelAttachmentConfig(runtimeID, name),
			ConfigStateChecks: []statecheck.StateCheck{expectLabelsAttached{want: true}},
		},
	}
	for _, kind := range []string{"agent", "skill"} {
		address := "multica_" + kind + "_label.test"
		steps = append(steps,
			resource.TestStep{
				ResourceName:                         address,
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateIdFunc:                    labelAttachmentImportID(address, kind+"_id"),
				ImportStateVerifyIdentifierAttribute: kind + "_id",
			},
			resource.TestStep{
				ResourceName:    address,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
		)
	}
	steps = append(steps, resource.TestStep{
		// Destroying only the attachments detaches the labels, which stay.
		Config:            labelAttachmentParents(runtimeID, name),
		ConfigStateChecks: []statecheck.StateCheck{expectLabelsAttached{want: false}},
	})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkLabelsDetached,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

func TestAccLabelAttachment_DetachedOutside_AttachesAgain(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-lbl-drift-%d", os.Getpid())
	var agentID, labelID string
	steps := []resource.TestStep{
		{
			Config: labelAttachmentConfig(runtimeID, name),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent_label.test", tfjsonpath.New("agent_id"), captureString{into: &agentID}),
				statecheck.ExpectKnownValue("multica_agent_label.test", tfjsonpath.New("label_id"), captureString{into: &labelID}),
			},
		},
		{
			PreConfig: func() {
				multicaClient, err := acceptanceClient()
				if err != nil {
					t.Fatal(err)
				}
				if err := multicaClient.Labels.Detach(t.Context(), client.AgentLabelOwner(client.AgentID(agentID)), client.LabelID(labelID)); err != nil {
					t.Fatal(err)
				}
			},
			Config: labelAttachmentConfig(runtimeID, name),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_agent_label.test", plancheck.ResourceActionCreate),
					plancheck.ExpectResourceAction("multica_skill_label.test", plancheck.ResourceActionNoop),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{expectLabelsAttached{want: true}},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkLabelsDetached,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's checks and failed t on a mismatch.
}

func TestAccLabelAttachment_LabelOfOtherResourceType_FailsPlan(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-lbl-type-%d", os.Getpid())
	steps := []resource.TestStep{
		{Config: labelAttachmentParents(runtimeID, name)},
		{
			// The skill label exists by now, so the plan can read its type.
			Config: labelAttachmentParents(runtimeID, name) + `
resource "multica_agent_label" "test" {
  agent_id = multica_agent.test.id
  label_id = multica_label.skill.id
}
`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Wrong label resource type`),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has checked the plan failed with the error above.
}

func TestAccLabelAttachment_Query_FindsAttachments(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-lbl-query-%d", os.Getpid())
	var agentID, agentLabelID, skillID, skillLabelID string
	steps := []resource.TestStep{
		{
			Config: labelAttachmentConfig(runtimeID, name),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent_label.test", tfjsonpath.New("agent_id"), captureString{into: &agentID}),
				statecheck.ExpectKnownValue("multica_agent_label.test", tfjsonpath.New("label_id"), captureString{into: &agentLabelID}),
				statecheck.ExpectKnownValue("multica_skill_label.test", tfjsonpath.New("skill_id"), captureString{into: &skillID}),
				statecheck.ExpectKnownValue("multica_skill_label.test", tfjsonpath.New("label_id"), captureString{into: &skillLabelID}),
			},
		},
		queryFinds("multica_agent_label", map[string]knownvalue.Check{
			"agent_id": expectCaptured{from: &agentID},
			"label_id": expectCaptured{from: &agentLabelID},
		}),
		queryFinds("multica_skill_label", map[string]knownvalue.Check{
			"skill_id": expectCaptured{from: &skillID},
			"label_id": expectCaptured{from: &skillLabelID},
		}),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		CheckDestroy:             checkLabelsDetached,
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run the query checks and failed t on a mismatch.
}

// labelAttachmentImportID returns the import ID <owner>/<label_id> of the
// attachment at address, whose owner attribute is ownerAttribute.
func labelAttachmentImportID(address, ownerAttribute string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[address]
		if !ok {
			return "", fmt.Errorf("%s not in state", address)
		}
		return rs.Primary.Attributes[ownerAttribute] + "/" + rs.Primary.Attributes["label_id"], nil
	}
}

// checkLabelsDetached fails while an attachment from the final state is
// still on its agent or skill.
func checkLabelsDetached(s *terraform.State) error {
	multicaClient, err := acceptanceClient()
	if err != nil {
		return err
	}
	ctx := context.Background()
	for _, rs := range s.RootModule().Resources {
		var attached []client.LabelID
		switch rs.Type {
		case "multica_agent_label":
			attached, err = multicaClient.Labels.ListAttached(ctx, client.AgentLabelOwner(client.AgentID(rs.Primary.Attributes["agent_id"])))
		case "multica_skill_label":
			attached, err = multicaClient.Labels.ListAttached(ctx, client.SkillLabelOwner(client.SkillID(rs.Primary.Attributes["skill_id"])))
		default:
			continue
		}
		if client.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}
		if client.HasLabel(attached, client.LabelID(rs.Primary.Attributes["label_id"])) {
			return fmt.Errorf("%s still attached after destroy", rs.Primary.Attributes["label_id"])
		}
	}
	return nil
}

// expectLabelsAttached is a statecheck.StateCheck that fails unless
// multica_label.agent is attached to multica_agent.test and
// multica_label.skill to multica_skill.test, or, with want false, unless
// neither is while both labels still exist.
type expectLabelsAttached struct {
	want bool
}

// CheckState looks the attachments up in Multica.
func (e expectLabelsAttached) CheckState(ctx context.Context, req statecheck.CheckStateRequest, resp *statecheck.CheckStateResponse) {
	ids := map[string]string{}
	for _, r := range req.State.Values.RootModule.Resources {
		if id, ok := r.AttributeValues["id"].(string); ok {
			ids[r.Address] = id
		}
	}
	multicaClient, err := acceptanceClient()
	if err != nil {
		resp.Error = err
		return
	}
	agentLabels, err := multicaClient.Labels.ListAttached(ctx, client.AgentLabelOwner(client.AgentID(ids["multica_agent.test"])))
	if err != nil {
		resp.Error = err
		return
	}
	skillLabels, err := multicaClient.Labels.ListAttached(ctx, client.SkillLabelOwner(client.SkillID(ids["multica_skill.test"])))
	if err != nil {
		resp.Error = err
		return
	}
	for label, attached := range map[string]bool{
		"multica_label.agent": client.HasLabel(agentLabels, client.LabelID(ids["multica_label.agent"])),
		"multica_label.skill": client.HasLabel(skillLabels, client.LabelID(ids["multica_label.skill"])),
	} {
		if _, err := multicaClient.Labels.Get(ctx, client.LabelID(ids[label])); err != nil {
			resp.Error = fmt.Errorf("%s: %w", label, err)
			return
		}
		if attached != e.want {
			resp.Error = fmt.Errorf("%s attached = %t, want %t", label, attached, e.want)
			return
		}
	}
}
