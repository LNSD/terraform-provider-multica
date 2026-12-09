package resources_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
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

func TestAgentUpdate_WithMcpConfigUnsetAndSetOutsideTerraform_KeepsServerDocument(t *testing.T) {
	//* Given
	fake := newAgentServer(t)
	steps := []resource.TestStep{
		{Config: agentWithMcpConfig("one", "")},
		{
			PreConfig: func() {
				fake.setAgentField("mcp_config", map[string]any{"mcpServers": map[string]any{}})
			},
			Config:   agentWithMcpConfig("one", ""),
			PlanOnly: true,
		},
		{Config: agentWithMcpConfig("two", "")},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	if mcpConfig := fake.agentField("mcp_config"); mcpConfig == nil {
		t.Errorf("server mcp_config = %v, want set", mcpConfig)
	}
}

func TestAgentUpdate_WithMcpConfigRemovedFromConfig_KeepsServerDocument(t *testing.T) {
	//* Given
	fake := newAgentServer(t)
	steps := []resource.TestStep{
		{Config: agentWithMcpConfig("one", `jsonencode({ mcpServers = {} })`)},
		{Config: agentWithMcpConfig("two", "")},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	if mcpConfig := fake.agentField("mcp_config"); mcpConfig == nil {
		t.Errorf("server mcp_config = %v, want set", mcpConfig)
	}
}

func TestAgentUpdate_WithMcpConfigJsonencodeNull_ClearsServerDocument(t *testing.T) {
	//* Given
	fake := newAgentServer(t)
	steps := []resource.TestStep{
		{Config: agentWithMcpConfig("one", `jsonencode({ mcpServers = {} })`)},
		{Config: agentWithMcpConfig("one", `jsonencode(null)`)},
		{Config: agentWithMcpConfig("one", `jsonencode(null)`), PlanOnly: true},
		{Config: agentWithMcpConfig("one", ""), PlanOnly: true},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	if mcpConfig := fake.agentField("mcp_config"); mcpConfig != nil {
		t.Errorf("server mcp_config = %v, want none", mcpConfig)
	}
}

func TestAgentUpdate_WithMcpConfigWORemovedFromConfig_KeepsServerDocument(t *testing.T) {
	//* Given
	fake := newAgentServer(t)
	writeOnly := `
resource "multica_agent" "test" {
  name                  = "a"
  description           = "one"
  runtime_id            = "r0000000-0000-4000-8000-000000000001"
  mcp_config_wo         = jsonencode({ mcpServers = {} })
  mcp_config_wo_version = 1
}
`
	steps := []resource.TestStep{
		{Config: writeOnly},
		{Config: agentWithMcpConfig("one", "")},
		{Config: agentWithMcpConfig("one", ""), PlanOnly: true},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	if mcpConfig := fake.agentField("mcp_config"); mcpConfig == nil {
		t.Errorf("server mcp_config = %v, want set", mcpConfig)
	}
}
