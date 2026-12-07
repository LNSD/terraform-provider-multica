package resources_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// skillID is the lower-case ID the fake server gives every skill, as
// Multica does.
const skillID = "5c2a0e0e-1111-4222-8333-944444444444"

// agentAndSkillServer is a fake Multica API that serves one skill and one
// agent. It counts the writes that create or change the agent; archiving it,
// which the test framework does at the end, is not counted.
type agentAndSkillServer struct {
	mutex       sync.Mutex
	agentWrites int
	agent       map[string]any
}

func newAgentAndSkillServer(t *testing.T) *agentAndSkillServer {
	t.Helper()
	fake := &agentAndSkillServer{}
	server := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(server.Close)
	t.Setenv("MULTICA_SERVER_URL", server.URL)
	t.Setenv("MULTICA_TOKEN", "mul_test")
	t.Setenv("MULTICA_WORKSPACE", "f51e759f-3104-4e9c-8d9c-15d12aef3087")
	return fake
}

func (f *agentAndSkillServer) serve(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	body := map[string]any{}
	// A GET or DELETE has no body; an empty map is what the handlers expect then.
	_ = json.NewDecoder(r.Body).Decode(&body)

	switch {
	case r.URL.Path == "/api/config":
		_, _ = w.Write([]byte(`{"server_version":"v0.14.1"}`))
	case strings.HasPrefix(r.URL.Path, "/api/skills"):
		_, _ = w.Write([]byte(`{"id":"` + skillID + `","name":"s","description":"","content":"c","files":[]}`))
	case strings.HasPrefix(r.URL.Path, "/api/agents"):
		if r.Method == http.MethodPost && r.URL.Path == "/api/agents" {
			f.agentWrites++
			f.agent = body
			f.agent["id"] = "a0000000-0000-4000-8000-000000000001"
			f.agent["max_concurrent_tasks"] = 1
			f.agent["skills"] = []any{}
		} else if r.Method == http.MethodPut {
			f.agentWrites++
		}
		_ = json.NewEncoder(w).Encode(f.agent)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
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
	if fake.agentWrites != 0 {
		t.Errorf("agent writes = %d, want 0", fake.agentWrites)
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
					writesBeforeUpdate = fake.agentWrites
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
	if fake.agentWrites != writesBeforeUpdate {
		t.Errorf("agent writes during update = %d, want 0", fake.agentWrites-writesBeforeUpdate)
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

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: unset},
			{
				// A skill bound in the UI after the agent was created.
				PreConfig: func() {
					fake.mutex.Lock()
					defer fake.mutex.Unlock()
					fake.agent["skills"] = []any{map[string]any{"id": skillID, "name": "s"}}
				},
				Config:   unset,
				PlanOnly: true,
			},
		},
	})
}
