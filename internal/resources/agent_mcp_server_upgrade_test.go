package resources_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// agentMCPServerIdentityV010 is the identity v0.1.0 stored for an
// assignment, version 0, with the server under mcp_server_id.
const agentMCPServerIdentityV010 = `{
  "agent_id": "a0000000-0000-4000-8000-000000000001",
  "mcp_server_id": "b0000000-0000-4000-8000-000000000001"
}`

func TestAgentMCPServerUpgradeIdentity_FromV010_NamesServerID(t *testing.T) {
	//* Given
	ctx := context.Background()
	server, err := testProviderFactories["multica"]()
	if err != nil {
		t.Fatal(err)
	}
	identityType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"agent_id":  tftypes.String,
		"server_id": tftypes.String,
	}}

	//* When
	resp, err := server.UpgradeResourceIdentity(ctx, &tfprotov6.UpgradeResourceIdentityRequest{
		TypeName:    "multica_agent_mcp_server",
		Version:     0,
		RawIdentity: &tfprotov6.RawState{JSON: []byte(agentMCPServerIdentityV010)},
	})

	//* Then
	if err != nil {
		t.Fatal(err)
	}
	for _, diagnostic := range resp.Diagnostics {
		t.Errorf("upgrade diagnostic: %s: %s", diagnostic.Summary, diagnostic.Detail)
	}
	if resp.UpgradedIdentity == nil {
		t.Fatal("no upgraded identity")
	}
	upgraded, err := resp.UpgradedIdentity.IdentityData.Unmarshal(identityType)
	if err != nil {
		t.Fatal(err)
	}
	want := tftypes.NewValue(identityType, map[string]tftypes.Value{
		"agent_id":  tftypes.NewValue(tftypes.String, "a0000000-0000-4000-8000-000000000001"),
		"server_id": tftypes.NewValue(tftypes.String, "b0000000-0000-4000-8000-000000000001"),
	})
	if !upgraded.Equal(want) {
		t.Errorf("upgraded identity is %v, want %v", upgraded, want)
	}
}
