package resources_test

import (
	"net/http"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// skillID is the lower-case ID the fake server gives every skill, as
// Multica does.
const skillID = "5c2a0e0e-1111-4222-8333-944444444444"

// newAgentAndSkillServer is an agentServer that also serves one skill.
func newAgentAndSkillServer(t *testing.T) *agentServer {
	t.Helper()
	fake := newAgentServer(t)
	skill := client.SkillWithFiles{
		Skill: client.Skill{ID: skillID, Name: "s", Content: "c"},
		Files: []client.SkillFile{},
	}
	fake.server.AnswerJSON("POST /api/skills", http.StatusOK, skill)
	fake.server.AnswerJSON("GET /api/skills/"+skillID, http.StatusOK, skill)
	fake.server.AnswerJSON("DELETE /api/skills/"+skillID, http.StatusNoContent, nil)
	return fake
}

// agentWithSkillIDs is a skill and an agent bound to it through skillIDs, an
// HCL expression.
func agentWithSkillIDs(skillIDs string) string {
	return `
resource "multica_skill" "example" {
  name    = "s"
  content = "c"
}

resource "multica_agent" "test" {
  name       = "a"
  runtime_id = "r0000000-0000-4000-8000-000000000001"
  skill_ids  = ` + skillIDs + `
}
`
}

func TestAgentCreate_WithSkillIDUpperCasedAtApply_WritesNoAgent(t *testing.T) {
	//* Given
	fake := newAgentAndSkillServer(t)
	// The skill ID is unknown at plan, so only the apply can see its case.
	config := agentWithSkillIDs(`[upper(multica_skill.example.id)]`)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: config, ExpectError: regexp.MustCompile(`is not a lower-case UUID`)},
		},
	})

	//* Then
	if writes := fake.writes(); writes != 0 {
		t.Errorf("agent writes = %d, want 0", writes)
	}
}

func TestAgentUpdate_WithSkillIDUpperCasedAtApply_WritesNothing(t *testing.T) {
	//* Given
	fake := newAgentAndSkillServer(t)
	var writesBeforeUpdate int

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: agentWithSkillIDs(`[]`),
				Check: func(_ *terraform.State) error {
					writesBeforeUpdate = fake.writes()
					return nil
				},
			},
			{
				// Tainting the skill makes its ID unknown at plan again.
				Taint:       []string{"multica_skill.example"},
				Config:      agentWithSkillIDs(`[upper(multica_skill.example.id)]`),
				ExpectError: regexp.MustCompile(`is not a lower-case UUID`),
			},
		},
	})

	//* Then
	if writes := fake.writes(); writes != writesBeforeUpdate {
		t.Errorf("agent writes during update = %d, want 0", writes-writesBeforeUpdate)
	}
}

func TestAgentPlan_WithSkillIDsUnsetAndSkillBoundOutsideTerraform_PlansNoChange(t *testing.T) {
	//* Given
	fake := newAgentAndSkillServer(t)
	unset := `
resource "multica_agent" "test" {
  name       = "a"
  runtime_id = "r0000000-0000-4000-8000-000000000001"
	//* Then
	// The framework fails a PlanOnly step whose plan is not empty.
}
`

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: unset},
			{
				// A skill bound in the UI after the agent was created.
				PreConfig: func() {
					fake.setAgentField("skills", []any{map[string]any{"id": skillID, "name": "s"}})
				},
				Config:   unset,
				PlanOnly: true,
			},
		},
	})
}
