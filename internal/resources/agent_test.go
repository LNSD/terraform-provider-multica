package resources

import (
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func TestMcpConfigValue_WithReorderedSameDocument_KeepsCurrentValue(t *testing.T) {
	//* Given
	current := types.StringValue(`{"b": 1, "a": 2}`)
	returned := json.RawMessage(`{"a":2,"b":1}`)

	//* When
	got := mcpConfigValue(current, returned)

	//* Then
	if !got.Equal(current) {
		t.Errorf("mcpConfigValue() = %s, want %s", got, current)
	}
}

func TestMcpConfigValue_WithDifferentDocument_ReturnsServerValue(t *testing.T) {
	//* Given
	current := types.StringValue(`{"a":1}`)
	returned := json.RawMessage(`{"a":2}`)

	//* When
	got := mcpConfigValue(current, returned)

	//* Then
	if got.ValueString() != `{"a":2}` {
		t.Errorf("mcpConfigValue() = %s, want %s", got, `{"a":2}`)
	}
}

func TestMcpConfigValue_WithJSONNull_ReturnsNull(t *testing.T) {
	//* Given
	current := types.StringNull()
	returned := json.RawMessage(`null`)

	//* When
	got := mcpConfigValue(current, returned)

	//* Then
	if !got.IsNull() {
		t.Errorf("mcpConfigValue() = %s, want null", got)
	}
}

func TestVisibilityFor_WithWorkspaceTarget_ReturnsWorkspace(t *testing.T) {
	//* Given
	targets, diags := invocationTargetsValue([]client.InvocationTarget{client.WorkspaceTarget()})
	if diags.HasError() {
		t.Fatalf("invocationTargetsValue() diagnostics = %v", diags)
	}

	//* When
	got := visibilityFor(types.StringValue(permissionModePublicTo), targets)

	//* Then
	if got.ValueString() != visibilityWorkspace {
		t.Errorf("visibilityFor() = %s, want %q", got, visibilityWorkspace)
	}
}

func TestVisibilityFor_WithMemberTargetOnly_ReturnsPrivate(t *testing.T) {
	//* Given
	targets, diags := invocationTargetsValue([]client.InvocationTarget{client.MemberTarget("m-1")})
	if diags.HasError() {
		t.Fatalf("invocationTargetsValue() diagnostics = %v", diags)
	}

	//* When
	got := visibilityFor(types.StringValue(permissionModePublicTo), targets)

	//* Then
	if got.ValueString() != visibilityPrivate {
		t.Errorf("visibilityFor() = %s, want %q", got, visibilityPrivate)
	}
}

func TestAgentModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewAgentResource()

	//* When
	diags := readNullStateInto(t, object, &agentModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("agentModel does not match the schema: %v", diags)
	}
}
