package resources_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("lbl")
	var attachments attachedLabels
	attached := multicatest.NewSnapshot[map[string]bool]("attached")
	detached := multicatest.NewSnapshot[map[string]bool]("detached")
	steps := []resource.TestStep{
		{
			Config:            labelAttachmentConfig(runtimeID, name),
			ConfigStateChecks: append(attachments.capture(), attached.Record(readLabelsAttached)),
		},
	}
	for _, kind := range []string{"agent", "skill"} {
		address := "multica_" + kind + "_label.test"
		steps = append(steps,
			resource.TestStep{
				ResourceName:                         address,
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateIdFunc:                    importID(address, kind+"_id", "label_id"),
				ImportStateVerifyIdentifierAttribute: kind + "_id",
			},
			resource.TestStep{ResourceName: address, ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
		)
	}
	steps = append(steps, resource.TestStep{
		// Destroying only the attachments detaches the labels, which stay.
		Config:            labelAttachmentParents(runtimeID, name),
		ConfigStateChecks: []statecheck.StateCheck{detached.Record(readLabelsAttached)},
	})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	assertLabelsAttached(t, attached, true)
	assertLabelsAttached(t, detached, false)
	assertLabelsDetached(t, attachments)
}

func TestAccAgentLabel_DetachedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("lbl-agent-off")
	var attachments attachedLabels
	reattached := multicatest.NewSnapshot[map[string]bool]("reattached")
	vanished := newRecreation("multica_agent_label.test")
	steps := vanished.steps(t, labelAttachmentConfig(runtimeID, name),
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.Labels.Detach(ctx, client.AgentLabelOwner(client.AgentID(attribute("agent_id"))), client.LabelID(attribute("label_id")))
		})
	steps[1].ConfigStateChecks = append(steps[1].ConfigStateChecks, append(attachments.capture(), reattached.Record(readLabelsAttached))...)

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	vanished.assertRecreated(t)
	vanished.recreating.Check(t, plancheck.ExpectResourceAction("multica_skill_label.test", plancheck.ResourceActionNoop))
	assertLabelsAttached(t, reattached, true)
	assertLabelsDetached(t, attachments)
}

func TestAccSkillLabel_DetachedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("lbl-skill-off")
	var attachments attachedLabels
	reattached := multicatest.NewSnapshot[map[string]bool]("reattached")
	vanished := newRecreation("multica_skill_label.test")
	steps := vanished.steps(t, labelAttachmentConfig(runtimeID, name),
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.Labels.Detach(ctx, client.SkillLabelOwner(client.SkillID(attribute("skill_id"))), client.LabelID(attribute("label_id")))
		})
	steps[1].ConfigStateChecks = append(steps[1].ConfigStateChecks, append(attachments.capture(), reattached.Record(readLabelsAttached))...)

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	vanished.assertRecreated(t)
	vanished.recreating.Check(t, plancheck.ExpectResourceAction("multica_agent_label.test", plancheck.ResourceActionNoop))
	assertLabelsAttached(t, reattached, true)
	assertLabelsDetached(t, attachments)
}

func TestAccLabelAttachment_LabelOfOtherResourceType_FailsPlan(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("lbl-type")
	var failed multicatest.Errors
	parents := multicatest.NewState("parents")
	steps := []resource.TestStep{
		{Config: labelAttachmentParents(runtimeID, name), ConfigStateChecks: []statecheck.StateCheck{parents.Record()}},
		{
			// The skill label exists by now, so the plan can read its type.
			Config: labelAttachmentParents(runtimeID, name) + `
resource "multica_agent_label" "test" {
  agent_id = multica_agent.test.id
  label_id = multica_label.skill.id
}
`,
			PlanOnly: true,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`Wrong label resource type`))
	assertDestroyed(t, parents, "multica_label", getLabel)
	assertDestroyed(t, parents, "multica_skill", getSkill)
}

func TestAccLabelAttachment_Query_FindsAttachments(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("lbl-query")
	var attachments attachedLabels
	agentLabels := multicatest.NewQuery("agent labels listed")
	skillLabels := multicatest.NewQuery("skill labels listed")
	steps := []resource.TestStep{
		{
			Config:            labelAttachmentConfig(runtimeID, name),
			ConfigStateChecks: attachments.capture(),
		},
		queryStep("multica_agent_label", agentLabels),
		queryStep("multica_skill_label", skillLabels),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	agentLabels.Check(t, expectFinds("multica_agent_label", map[string]knownvalue.Check{
		"agent_id": expectCaptured{from: &attachments.agentID},
		"label_id": expectCaptured{from: &attachments.agentLabelID},
	})...)
	skillLabels.Check(t, expectFinds("multica_skill_label", map[string]knownvalue.Check{
		"skill_id": expectCaptured{from: &attachments.skillID},
		"label_id": expectCaptured{from: &attachments.skillLabelID},
	})...)
	assertLabelsDetached(t, attachments)
}

// attachedLabels holds the IDs of the two attachments of
// labelAttachmentConfig, captured from a step's state.
type attachedLabels struct {
	agentID, agentLabelID, skillID, skillLabelID string
}

// capture returns the checks that capture the attachments' IDs.
func (a *attachedLabels) capture() []statecheck.StateCheck {
	return []statecheck.StateCheck{
		statecheck.ExpectKnownValue("multica_agent_label.test", tfjsonpath.New("agent_id"), captureString{into: &a.agentID}),
		statecheck.ExpectKnownValue("multica_agent_label.test", tfjsonpath.New("label_id"), captureString{into: &a.agentLabelID}),
		statecheck.ExpectKnownValue("multica_skill_label.test", tfjsonpath.New("skill_id"), captureString{into: &a.skillID}),
		statecheck.ExpectKnownValue("multica_skill_label.test", tfjsonpath.New("label_id"), captureString{into: &a.skillLabelID}),
	}
}

// assertLabelsDetached fails t while an attachment is still on its agent
// or skill after resource.Test has destroyed them. An owner already gone
// holds no attachment.
func assertLabelsDetached(t *testing.T, a attachedLabels) {
	t.Helper()
	multicaClient := requireAcceptanceClient(t)
	for owner, label := range map[client.LabelOwner]string{
		client.AgentLabelOwner(client.AgentID(a.agentID)): a.agentLabelID,
		client.SkillLabelOwner(client.SkillID(a.skillID)): a.skillLabelID,
	} {
		attached, err := multicaClient.Labels.ListAttached(t.Context(), owner)
		if client.IsNotFound(err) {
			continue
		}
		if err != nil {
			t.Errorf("Labels.ListAttached() error = %v", err)
			continue
		}
		if client.HasLabel(attached, client.LabelID(label)) {
			t.Errorf("%s still attached after destroy", label)
		}
	}
}

// assertLabelsAttached fails t unless both labels existed at the recorded
// step and each one's attachment is want.
func assertLabelsAttached(t *testing.T, recorded *multicatest.Snapshot[map[string]bool], want bool) {
	t.Helper()
	attachments, ok := recorded.Object(t)
	if !ok {
		return
	}
	for label, attached := range attachments {
		if attached != want {
			t.Errorf("%s: %s attached = %t, want %t", recorded.Step(), label, attached, want)
		}
	}
}

// readLabelsAttached reads, for each label of labelAttachmentParents,
// whether it is attached to its object, failing when a label is gone.
func readLabelsAttached(ctx context.Context, state *tfjson.State) (map[string]bool, error) {
	ids := map[string]string{}
	for _, address := range []string{"multica_agent.test", "multica_skill.test", "multica_label.agent", "multica_label.skill"} {
		id, err := multicatest.StateID(state, address)
		if err != nil {
			return nil, err
		}
		ids[address] = id
	}
	multicaClient, err := acceptanceClient()
	if err != nil {
		return nil, err
	}
	agentLabels, err := multicaClient.Labels.ListAttached(ctx, client.AgentLabelOwner(client.AgentID(ids["multica_agent.test"])))
	if err != nil {
		return nil, err
	}
	skillLabels, err := multicaClient.Labels.ListAttached(ctx, client.SkillLabelOwner(client.SkillID(ids["multica_skill.test"])))
	if err != nil {
		return nil, err
	}
	attached := map[string]bool{
		"multica_label.agent": client.HasLabel(agentLabels, client.LabelID(ids["multica_label.agent"])),
		"multica_label.skill": client.HasLabel(skillLabels, client.LabelID(ids["multica_label.skill"])),
	}
	for label := range attached {
		if _, err := multicaClient.Labels.Get(ctx, client.LabelID(ids[label])); err != nil {
			return nil, fmt.Errorf("%s: %w", label, err)
		}
	}
	return attached, nil
}

func TestAccLabelAttachment_AttachedOutside_FailsCreateUntilImported(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("lbl-adopt")
	var agentID, agentLabelID, skillID, skillLabelID string
	imported := multicatest.NewPlan("imported")
	attachOutside := func() {
		multicaClient := requireAcceptanceClient(t)
		if err := multicaClient.Labels.Attach(t.Context(), client.AgentLabelOwner(client.AgentID(agentID)), client.LabelID(agentLabelID)); err != nil {
			t.Fatal(err)
		}
		if err := multicaClient.Labels.Attach(t.Context(), client.SkillLabelOwner(client.SkillID(skillID)), client.LabelID(skillLabelID)); err != nil {
			t.Fatal(err)
		}
	}
	steps := []resource.TestStep{
		{
			Config: labelAttachmentParents(runtimeID, name),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("id"), captureString{into: &agentID}),
				statecheck.ExpectKnownValue("multica_label.agent", tfjsonpath.New("id"), captureString{into: &agentLabelID}),
				statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("id"), captureString{into: &skillID}),
				statecheck.ExpectKnownValue("multica_label.skill", tfjsonpath.New("id"), captureString{into: &skillLabelID}),
			},
		},
		{
			PreConfig:   attachOutside,
			Config:      labelAttachmentConfig(runtimeID, name),
			ExpectError: regexp.MustCompile(`terraform import multica_(agent|skill)_label\.<name>`),
		},
	}
	for _, kind := range []string{"agent", "skill"} {
		address := "multica_" + kind + "_label.test"
		steps = append(steps, resource.TestStep{
			ResourceName: address,
			ImportState:  true,
			ImportStateIdFunc: func(*terraform.State) (string, error) {
				if kind == "agent" {
					return agentID + "/" + agentLabelID, nil
				}
				return skillID + "/" + skillLabelID, nil
			},
			ImportStatePersist: true,
		})
	}
	steps = append(steps, resource.TestStep{
		Config:           labelAttachmentConfig(runtimeID, name),
		ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{imported.Record()}},
	})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	imported.Check(t, plancheck.ExpectEmptyPlan())
}
