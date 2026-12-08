package resources

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

const (
	updateTestAgentID = "a0000000-0000-4000-8000-000000000001"
	updateTestSkillID = "5c2a0e0e-1111-4222-8333-944444444444"
)

// failingAgentServer answers the agent update with the requested agent and
// fails the write to failPath with a 500.
func failingAgentServer(t *testing.T, failPath string) *client.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == failPath {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if r.Method == http.MethodPut && r.URL.Path == "/api/agents/"+updateTestAgentID {
			agent := map[string]any{}
			if err := json.NewDecoder(r.Body).Decode(&agent); err != nil {
				t.Errorf("decoding the agent update: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			agent["id"] = updateTestAgentID
			agent["permission_mode"] = "private"
			agent["skills"] = []any{}
			if err := json.NewEncoder(w).Encode(agent); err != nil {
				t.Errorf("encoding the updated agent: %v", err)
			}
			return
		}
		if r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/api/agents/") {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)
	c, err := client.New(client.Config{ServerURL: server.URL, Token: "mul_test", WorkspaceID: "w"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// agentUpdateModel is an agent with the given name, env and skill bindings.
func agentUpdateModel(name, envValue string, skillIDs ...string) agentModel {
	skills := []attr.Value{}
	for _, id := range skillIDs {
		skills = append(skills, types.StringValue(id))
	}
	return agentModel{
		ID:                 types.StringValue(updateTestAgentID),
		Name:               types.StringValue(name),
		Description:        types.StringValue(""),
		Instructions:       types.StringValue(""),
		AvatarURL:          types.StringNull(),
		RuntimeID:          types.StringValue("r0000000-0000-4000-8000-000000000001"),
		Model:              types.StringValue(""),
		ThinkingLevel:      types.StringValue(""),
		CustomArgs:         types.ListValueMust(types.StringType, []attr.Value{}),
		CustomEnv:          types.MapValueMust(types.StringType, map[string]attr.Value{"A": types.StringValue(envValue)}),
		CustomEnvWO:        types.MapNull(types.StringType),
		McpConfig:          types.StringNull(),
		Visibility:         types.StringValue(visibilityPrivate),
		PermissionMode:     types.StringValue(permissionModePrivate),
		InvocationTargets:  types.SetValueMust(invocationTargetType, []attr.Value{}),
		MaxConcurrentTasks: types.Int64Value(1),
		SkillIDs:           types.SetValueMust(types.StringType, skills),

		ConversationStarters:     types.ListNull(types.ObjectType{AttrTypes: conversationStarterAttrTypes}),
		ServiceTier:              types.StringNull(),
		ToolDetailsVisibility:    types.StringNull(),
		ComposioToolkitAllowlist: types.SetNull(types.StringType),
		RuntimeConfig:            types.StringNull(),
	}
}

// updateAgent runs Update from prior to planned and returns the state it saved.
func updateAgent(t *testing.T, c *client.Client, prior, planned agentModel) (agentModel, bool) {
	t.Helper()
	ctx := t.Context()
	r := &agentResource{client: c}
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	s := schemaResp.Schema

	config := planned
	config.Visibility = types.StringNull()
	config.PermissionMode = types.StringNull()
	config.InvocationTargets = types.SetNull(invocationTargetType)
	req := resource.UpdateRequest{
		Plan:   tfsdk.Plan{Schema: s},
		State:  tfsdk.State{Schema: s},
		Config: tfsdk.Config{Schema: s},
	}
	diags := req.Plan.Set(ctx, &planned)
	diags.Append(req.State.Set(ctx, &prior)...)
	var raw tfsdk.State
	raw.Schema = s
	diags.Append(raw.Set(ctx, &config)...)
	req.Config.Raw = raw.Raw
	if diags.HasError() {
		t.Fatalf("building the request: %v", diags)
	}
	// As the framework does, the response starts from the prior state and
	// the planned identity, null here as in a state written before identity.
	identitySchema := idIdentitySchema()
	resp := resource.UpdateResponse{
		State:    tfsdk.State{Schema: s, Raw: req.State.Raw},
		Identity: &tfsdk.ResourceIdentity{Schema: identitySchema, Raw: tftypes.NewValue(identitySchema.Type().TerraformType(ctx), nil)},
	}

	r.Update(ctx, req, &resp)

	var saved agentModel
	if d := resp.State.Get(ctx, &saved); d.HasError() {
		t.Fatalf("reading the saved state: %v", d)
	}
	return saved, resp.Diagnostics.HasError()
}

func TestAgentUpdate_WithEnvWriteFailing_SavesNewAgentAndOldEnv(t *testing.T) {
	//* Given
	c := failingAgentServer(t, "/api/agents/"+updateTestAgentID+"/env")
	prior := agentUpdateModel("old", "1")
	planned := agentUpdateModel("new", "2")

	//* When
	saved, failed := updateAgent(t, c, prior, planned)

	//* Then
	if !failed {
		t.Fatal("Update() reported no error")
	}
	if saved.Name.ValueString() != "new" {
		t.Errorf("saved name = %s, want new", saved.Name)
	}
	if !saved.CustomEnv.Equal(prior.CustomEnv) {
		t.Errorf("saved custom_env = %s, want %s", saved.CustomEnv, prior.CustomEnv)
	}
}

func TestAgentUpdate_WithSkillsWriteFailing_SavesAllButNewBindings(t *testing.T) {
	//* Given
	c := failingAgentServer(t, "/api/agents/"+updateTestAgentID+"/skills")
	prior := agentUpdateModel("old", "1")
	planned := agentUpdateModel("new", "2", updateTestSkillID)

	//* When
	saved, failed := updateAgent(t, c, prior, planned)

	//* Then
	if !failed {
		t.Fatal("Update() reported no error")
	}
	if saved.Name.ValueString() != "new" {
		t.Errorf("saved name = %s, want new", saved.Name)
	}
	if !saved.CustomEnv.Equal(planned.CustomEnv) {
		t.Errorf("saved custom_env = %s, want %s", saved.CustomEnv, planned.CustomEnv)
	}
	if !saved.SkillIDs.Equal(prior.SkillIDs) {
		t.Errorf("saved skill_ids = %s, want %s", saved.SkillIDs, prior.SkillIDs)
	}
}
