package resources_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func agentWithMcpConfig(description, mcpConfig string) string {
	config := `
resource "multica_agent" "test" {
  name        = "a"
  description = "` + description + `"
  runtime_id  = "r0000000-0000-4000-8000-000000000001"
`
	if mcpConfig != "" {
		config += "  mcp_config = " + mcpConfig + "\n"
	}
	return config + "}\n"
}

func (f *agentEnvServer) checkMcpConfig(t *testing.T, wantSet bool) func(*terraform.State) error {
	t.Helper()
	return func(*terraform.State) error {
		f.mutex.Lock()
		defer f.mutex.Unlock()
		if got := f.agent["mcp_config"] != nil; got != wantSet {
			t.Errorf("server mcp_config = %v, want set = %v", f.agent["mcp_config"], wantSet)
		}
		return nil
	}
}

func TestAgentUpdate_WithMcpConfigUnsetAndSetOutsideTerraform_KeepsServerDocument(t *testing.T) {
	//* Given
	fake := newAgentEnvServer(t)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: agentWithMcpConfig("one", "")},
			{
				PreConfig: func() {
					fake.mutex.Lock()
					defer fake.mutex.Unlock()
					fake.agent["mcp_config"] = map[string]any{"mcpServers": map[string]any{}}
				},
				Config:   agentWithMcpConfig("one", ""),
				PlanOnly: true,
			},
			//* Then
			{Config: agentWithMcpConfig("two", ""), Check: fake.checkMcpConfig(t, true)},
		},
	})
}

func TestAgentUpdate_WithMcpConfigRemovedFromConfig_KeepsServerDocument(t *testing.T) {
	//* Given
	fake := newAgentEnvServer(t)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: agentWithMcpConfig("one", `jsonencode({ mcpServers = {} })`)},
			//* Then
			{Config: agentWithMcpConfig("two", ""), Check: fake.checkMcpConfig(t, true)},
		},
	})
}

func TestAgentUpdate_WithMcpConfigJsonencodeNull_ClearsServerDocument(t *testing.T) {
	//* Given
	fake := newAgentEnvServer(t)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: agentWithMcpConfig("one", `jsonencode({ mcpServers = {} })`)},
			//* Then
			{Config: agentWithMcpConfig("one", `jsonencode(null)`), Check: fake.checkMcpConfig(t, false)},
			{Config: agentWithMcpConfig("one", `jsonencode(null)`), PlanOnly: true},
			{Config: agentWithMcpConfig("one", ""), PlanOnly: true},
		},
	})
}

func TestAgentUpdate_WithMcpConfigWORemovedFromConfig_KeepsServerDocument(t *testing.T) {
	//* Given
	fake := newAgentEnvServer(t)
	writeOnly := `
resource "multica_agent" "test" {
  name                  = "a"
  description           = "one"
  runtime_id            = "r0000000-0000-4000-8000-000000000001"
  mcp_config_wo         = jsonencode({ mcpServers = {} })
  mcp_config_wo_version = 1
}
`

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: writeOnly},
			//* Then
			{Config: agentWithMcpConfig("one", ""), Check: fake.checkMcpConfig(t, true)},
			{Config: agentWithMcpConfig("one", ""), PlanOnly: true},
		},
	})
}
