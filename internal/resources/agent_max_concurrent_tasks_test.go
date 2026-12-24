package resources

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// validateMaxConcurrentTasks runs ValidateConfig on an agent configuration
// setting max_concurrent_tasks to value, and returns its diagnostics.
func validateMaxConcurrentTasks(t *testing.T, value int64) diag.Diagnostics {
	t.Helper()
	ctx := t.Context()
	r := &agentResource{}
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	config := agentUpdateModel("agent", "1")
	config.Visibility = types.StringNull()
	config.PermissionMode = types.StringNull()
	config.InvocationTargets = types.SetNull(invocationTargetType)
	config.MaxConcurrentTasks = types.Int64Value(value)
	raw := tfsdk.State{Schema: schemaResp.Schema}
	if d := raw.Set(ctx, &config); d.HasError() {
		t.Fatalf("building the configuration: %v", d)
	}
	req := resource.ValidateConfigRequest{Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: raw.Raw}}

	var resp resource.ValidateConfigResponse
	r.ValidateConfig(ctx, req, &resp)
	return resp.Diagnostics
}

func TestAgentValidateConfig_WithMaxConcurrentTasksAboveInt32_ReturnsAttributeError(t *testing.T) {
	//* Given
	value := int64(2147483648)

	//* When
	diags := validateMaxConcurrentTasks(t, value)

	//* Then
	if diags.ErrorsCount() != 1 {
		t.Fatalf("ValidateConfig(%d) errors = %v, want one", value, diags.Errors())
	}
	withPath, ok := diags.Errors()[0].(diag.DiagnosticWithPath)
	if !ok || !withPath.Path().Equal(path.Root("max_concurrent_tasks")) {
		t.Errorf("ValidateConfig(%d) error = %v, want an attribute error on max_concurrent_tasks", value, diags.Errors()[0])
	}
}

func TestAgentValidateConfig_WithMaxConcurrentTasksInRange_ReturnsNoError(t *testing.T) {
	//* Given
	value := int64(50)

	//* When
	diags := validateMaxConcurrentTasks(t, value)

	//* Then
	if diags.HasError() {
		t.Errorf("ValidateConfig(%d) diagnostics = %v, want none", value, diags)
	}
}

func TestAgentUpdate_RenameWithMaxConcurrentTasksUnset_DoesNotSendIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	agentPath := "/api/agents/" + updateTestAgentID
	server.AnswerJSON("PUT "+agentPath, http.StatusOK, client.Agent{ID: updateTestAgentID, Name: "new", MaxConcurrentTasks: 1})
	c := newClient(t, server.URL)
	prior := agentUpdateModel("old", "1")
	planned := agentUpdateModel("new", "1")
	config := agentModel{
		Name:                     planned.Name,
		RuntimeID:                planned.RuntimeID,
		CustomArgs:               types.ListNull(types.StringType),
		CustomEnv:                types.MapNull(types.StringType),
		CustomEnvWO:              types.MapNull(types.StringType),
		InvocationTargets:        types.SetNull(invocationTargetType),
		SkillIDs:                 types.SetNull(types.StringType),
		ConversationStarters:     planned.ConversationStarters,
		ComposioToolkitAllowlist: planned.ComposioToolkitAllowlist,
	}

	//* When
	runUpdate(t, &agentResource{client: c}, &prior, &planned, &config)

	//* Then
	expectWrite(t, server, http.MethodPut, agentPath, "name", "runtime_id")
}
