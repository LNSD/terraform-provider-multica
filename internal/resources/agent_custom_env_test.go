package resources_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const envTestAgentPath = "/api/agents/a0000000-0000-4000-8000-000000000001"

// agentEnvServer is a fake Multica API that serves one agent and its
// environment variables. It counts the calls to the env endpoints, and
// refuses them when refuseEnv is set, as Multica does for a member who is
// not the agent's owner or a workspace admin.
type agentEnvServer struct {
	mutex     sync.Mutex
	agent     map[string]any
	env       map[string]any
	envCalls  int
	refuseEnv bool
}

func newAgentEnvServer(t *testing.T) *agentEnvServer {
	t.Helper()
	fake := &agentEnvServer{env: map[string]any{}}
	server := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(server.Close)
	t.Setenv("MULTICA_SERVER_URL", server.URL)
	t.Setenv("MULTICA_TOKEN", "mul_test")
	t.Setenv("MULTICA_WORKSPACE", "f51e759f-3104-4e9c-8d9c-15d12aef3087")
	return fake
}

func (f *agentEnvServer) serve(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	body := map[string]any{}
	_ = json.NewDecoder(r.Body).Decode(&body)

	switch {
	case r.URL.Path == "/api/config":
		_, _ = w.Write([]byte(`{"server_version":"v0.14.1"}`))
	case r.URL.Path == envTestAgentPath+"/env":
		f.envCalls++
		if f.refuseEnv {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"forbidden"}`))
			return
		}
		if r.Method == http.MethodPut {
			f.env, _ = body["custom_env"].(map[string]any)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"custom_env": f.env})
	case strings.HasPrefix(r.URL.Path, "/api/agents"):
		if r.Method == http.MethodPost && r.URL.Path == "/api/agents" {
			if env, ok := body["custom_env"].(map[string]any); ok {
				f.env = env
			}
			delete(body, "custom_env")
			f.agent = body
			f.agent["id"] = "a0000000-0000-4000-8000-000000000001"
			f.agent["max_concurrent_tasks"] = 1
			f.agent["skills"] = []any{}
		} else if r.Method == http.MethodPut && r.URL.Path == envTestAgentPath {
			for key, value := range body {
				f.agent[key] = value
			}
		}
		response := map[string]any{"has_custom_env": len(f.env) > 0}
		for key, value := range f.agent {
			response[key] = value
		}
		_ = json.NewEncoder(w).Encode(response)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// setEnvOutside sets the agent's variables as the UI would, and resets the
// call count so a test sees only the calls Terraform made after it.
func (f *agentEnvServer) setEnvOutside() {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.env = map[string]any{"SECRET": "from-ui"}
	f.envCalls = 0
}

func (f *agentEnvServer) checkEnvCalls(t *testing.T, want int) func(*terraform.State) error {
	t.Helper()
	return func(*terraform.State) error {
		f.mutex.Lock()
		defer f.mutex.Unlock()
		if f.envCalls != want {
			t.Errorf("env endpoint calls = %d, want %d", f.envCalls, want)
		}
		return nil
	}
}

func agentWithCustomEnv(customEnv string) string {
	config := `
resource "multica_agent" "test" {
  name       = "a"
  runtime_id = "r0000000-0000-4000-8000-000000000001"
`
	if customEnv != "" {
		config += "  custom_env = " + customEnv + "\n"
	}
	return config + "}\n"
}

func TestAgentPlan_WithCustomEnvUnsetAndEnvSetOutsideTerraform_PlansNoChange(t *testing.T) {
	//* Given
	fake := newAgentEnvServer(t)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: agentWithCustomEnv("")},
			{
				PreConfig: fake.setEnvOutside,
				Config:    agentWithCustomEnv(""),
				PlanOnly:  true,
			},
			//* Then
			{Config: agentWithCustomEnv(""), Check: fake.checkEnvCalls(t, 0)},
		},
	})
}

func TestAgentRead_WithCustomEnvUnsetAndEnvEndpointsRefused_Succeeds(t *testing.T) {
	//* Given
	fake := newAgentEnvServer(t)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: agentWithCustomEnv("")},
			{
				PreConfig: func() {
					fake.setEnvOutside()
					fake.mutex.Lock()
					defer fake.mutex.Unlock()
					fake.refuseEnv = true
				},
				//* Then
				RefreshState: true,
			},
		},
	})
}

func TestAgentUpdate_WithCustomEnvRemovedFromConfig_PlansNoChangeAndWritesNothing(t *testing.T) {
	//* Given
	fake := newAgentEnvServer(t)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: agentWithCustomEnv(`{ A = "1" }`)},
			{Config: agentWithCustomEnv(""), PlanOnly: true},
			{
				PreConfig: func() {
					fake.mutex.Lock()
					defer fake.mutex.Unlock()
					fake.envCalls = 0
				},
				Config: agentWithCustomEnv(""),
				//* Then
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("multica_agent.test", "custom_env.A", "1"),
					// A write would have sent {} and cleared it.
					func(*terraform.State) error {
						fake.mutex.Lock()
						defer fake.mutex.Unlock()
						if fake.env["A"] != "1" {
							t.Errorf("server custom_env = %v, want A=1", fake.env)
						}
						return nil
					},
				),
			},
		},
	})
}

func TestAgentImport_WithCustomEnvUnset_PlansNoChange(t *testing.T) {
	//* Given
	fake := newAgentEnvServer(t)
	fake.env = map[string]any{"SECRET": "from-ui"}
	fake.agent = map[string]any{
		"id":                   "a0000000-0000-4000-8000-000000000001",
		"name":                 "a",
		"runtime_id":           "r0000000-0000-4000-8000-000000000001",
		"max_concurrent_tasks": 1,
		"skills":               []any{},
	}
	importing := `
import {
  to = multica_agent.test
  id = "a0000000-0000-4000-8000-000000000001"
}
` + agentWithCustomEnv("")

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: importing,
				//* Then
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr("multica_agent.test", "custom_env.%"),
					fake.checkEnvCalls(t, 0),
				),
			},
			{Config: agentWithCustomEnv(""), PlanOnly: true},
		},
	})
}

func TestAgentUpdate_WithCustomEnvWORemovedFromConfig_KeepsServerEnv(t *testing.T) {
	//* Given
	fake := newAgentEnvServer(t)
	writeOnly := `
resource "multica_agent" "test" {
  name                  = "a"
  runtime_id            = "r0000000-0000-4000-8000-000000000001"
  custom_env_wo         = { A = "1" }
  custom_env_wo_version = 1
}
`

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: writeOnly},
			{
				PreConfig: fake.setEnvOutside,
				Config:    agentWithCustomEnv(""),
				//* Then
				// Only the version leaves state; the env endpoint is not called.
				Check: fake.checkEnvCalls(t, 0),
			},
		},
	})
}
