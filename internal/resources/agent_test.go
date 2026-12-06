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

func TestVisibilityOf_WithWorkspaceTarget_ReturnsWorkspace(t *testing.T) {
	//* Given
	agent := &client.Agent{
		PermissionMode:    client.PermissionModePublicTo,
		InvocationTargets: []client.InvocationTarget{client.WorkspaceTarget()},
	}

	//* When
	got := visibilityOf(agent)

	//* Then
	if got != visibilityWorkspace {
		t.Errorf("visibilityOf() = %q, want %q", got, visibilityWorkspace)
	}
}

func TestVisibilityOf_WithMemberTargetOnly_ReturnsPrivate(t *testing.T) {
	//* Given
	agent := &client.Agent{
		PermissionMode:    client.PermissionModePublicTo,
		InvocationTargets: []client.InvocationTarget{client.MemberTarget("m-1")},
	}

	//* When
	got := visibilityOf(agent)

	//* Then
	if got != visibilityPrivate {
		t.Errorf("visibilityOf() = %q, want %q", got, visibilityPrivate)
	}
}
