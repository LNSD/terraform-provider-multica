package resources_test

import (
	"net/http"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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
	var failed multicatest.Errors
	// The skill ID is unknown at plan, so only the apply can see its case.
	steps := []resource.TestStep{{Config: agentWithSkillIDs(`[upper(multica_skill.example.id)]`)}}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`is not a lower-case UUID`))
	if writes := fake.writes(); writes != 0 {
		t.Errorf("agent writes = %d, want 0", writes)
	}
}

func TestAgentUpdate_WithSkillIDUpperCasedAtApply_WritesNothing(t *testing.T) {
	//* Given
	fake := newAgentAndSkillServer(t)
	var failed multicatest.Errors
	var writesBeforeUpdate int
	steps := []resource.TestStep{
		{Config: agentWithSkillIDs(`[]`)},
		{
			// Tainting the skill makes its ID unknown at plan again.
			PreConfig: fake.recordWrites(&writesBeforeUpdate),
			Taint:     []string{"multica_skill.example"},
			Config:    agentWithSkillIDs(`[upper(multica_skill.example.id)]`),
		},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`is not a lower-case UUID`))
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
}
`
	replanned := multicatest.NewPlan("replanned")
	steps := []resource.TestStep{
		{Config: unset},
		{
			// A skill bound in the UI after the agent was created.
			PreConfig: fake.bindSkill(skillID),
			Config:    unset,
			PlanOnly:  true,
			// A PlanOnly step skips PreApply; its plan is checked here.
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPreRefresh: []plancheck.PlanCheck{replanned.Record()}},
		},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	replanned.Check(t, plancheck.ExpectEmptyPlan())
}

// bindSkill returns a PreConfig that binds the skill id to the agent on the
// server, as the UI does.
func (f *agentServer) bindSkill(id string) func() {
	return func() {
		f.setAgentField("skills", []any{map[string]any{"id": id, "name": "s"}})
	}
}
