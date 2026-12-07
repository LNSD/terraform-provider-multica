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

// agentServer is a fake Multica API that serves one agent and applies
// the fields of each update, as Multica does. It keeps the last update body.
type agentServer struct {
	mutex      sync.Mutex
	agent      map[string]any
	lastUpdate map[string]any
	redact     bool
}

func newAgentServer(t *testing.T) *agentServer {
	t.Helper()
	fake := &agentServer{}
	server := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(server.Close)
	t.Setenv("MULTICA_SERVER_URL", server.URL)
	t.Setenv("MULTICA_TOKEN", "mul_test")
	t.Setenv("MULTICA_WORKSPACE", "f51e759f-3104-4e9c-8d9c-15d12aef3087")
	return fake
}

func (f *agentServer) serve(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	body := map[string]any{}
	_ = json.NewDecoder(r.Body).Decode(&body)

	switch {
	case r.URL.Path == "/api/config":
		_, _ = w.Write([]byte(`{"server_version":"v0.14.1"}`))
	case strings.HasPrefix(r.URL.Path, "/api/agents"):
		if r.Method == http.MethodPost && r.URL.Path == "/api/agents" {
			f.agent = body
			f.agent["id"] = "a0000000-0000-4000-8000-000000000001"
			f.agent["max_concurrent_tasks"] = 1
			f.agent["skills"] = []any{}
			if _, ok := f.agent["custom_args"]; !ok {
				f.agent["custom_args"] = []any{}
			}
		} else if r.Method == http.MethodPut && r.URL.Path == "/api/agents/a0000000-0000-4000-8000-000000000001" {
			f.lastUpdate = body
			for key, value := range body {
				f.agent[key] = value
			}
		}
		response := map[string]any{}
		for key, value := range f.agent {
			response[key] = value
		}
		if f.redact {
			response["custom_args"] = []any{"--token", "****"}
			response["custom_args_redacted"] = true
		}
		_ = json.NewEncoder(w).Encode(response)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// setArgs sets the agent's arguments as the UI would.
func (f *agentServer) setArgs(args ...any) func() {
	return func() {
		f.mutex.Lock()
		defer f.mutex.Unlock()
		f.agent["custom_args"] = args
	}
}

func agentWithCustomArgs(name, customArgs string) string {
	config := `
resource "multica_agent" "test" {
  name       = "` + name + `"
  runtime_id = "r0000000-0000-4000-8000-000000000001"
`
	if customArgs != "" {
		config += "  custom_args = " + customArgs + "\n"
	}
	return config + "}\n"
}

func TestAgentPlan_WithCustomArgsUnsetAndArgsSetOutsideTerraform_PlansNoChange(t *testing.T) {
	//* Given
	fake := newAgentServer(t)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: agentWithCustomArgs("a", "")},
			{
				PreConfig: fake.setArgs("--verbose"),
				Config:    agentWithCustomArgs("a", ""),
				PlanOnly:  true,
			},
		},
	})
}

func TestAgentUpdate_WithCustomArgsUnset_SendsNoCustomArgs(t *testing.T) {
	//* Given
	fake := newAgentServer(t)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: agentWithCustomArgs("a", "")},
			{
				PreConfig: fake.setArgs("--verbose"),
				Config:    agentWithCustomArgs("b", ""),
				//* Then
				Check: func(*terraform.State) error {
					fake.mutex.Lock()
					defer fake.mutex.Unlock()
					if _, sent := fake.lastUpdate["custom_args"]; sent {
						t.Errorf("update body = %v, want no custom_args field", fake.lastUpdate)
					}
					return nil
				},
			},
		},
	})
}

func TestAgentUpdate_WithEmptyCustomArgs_RemovesArgsSetOutsideTerraform(t *testing.T) {
	//* Given
	fake := newAgentServer(t)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: agentWithCustomArgs("a", "[]")},
			{
				PreConfig: fake.setArgs("--verbose"),
				Config:    agentWithCustomArgs("a", "[]"),
				//* Then
				Check: resource.TestCheckResourceAttr("multica_agent.test", "custom_args.#", "0"),
			},
		},
	})
	if args, _ := fake.agent["custom_args"].([]any); len(args) != 0 {
		t.Errorf("server custom_args = %v, want none", fake.agent["custom_args"])
	}
}

func TestAgentCreate_WithCustomArgsUnsetAndRedacted_StoresNull(t *testing.T) {
	//* Given
	fake := newAgentServer(t)
	fake.redact = true

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: agentWithCustomArgs("a", ""),
				//* Then
				Check: resource.TestCheckNoResourceAttr("multica_agent.test", "custom_args.#"),
			},
			// The framework also fails a step whose next plan is not empty.
			{Config: agentWithCustomArgs("a", ""), PlanOnly: true},
		},
	})
}

func TestAgentImport_WithCustomArgsUnsetAndRedacted_PlansNoChange(t *testing.T) {
	//* Given
	fake := newAgentServer(t)
	fake.redact = true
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
` + agentWithCustomArgs("a", "")

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: importing,
				//* Then
				Check: func(state *terraform.State) error {
					attributes := state.RootModule().Resources["multica_agent.test"].Primary.Attributes
					if count, ok := attributes["custom_args.#"]; ok {
						t.Errorf("imported custom_args.# = %s, want null", count)
					}
					return nil
				},
			},
			// The framework fails a plan-only step whose plan is not empty.
			{Config: agentWithCustomArgs("a", ""), PlanOnly: true},
		},
	})
}
