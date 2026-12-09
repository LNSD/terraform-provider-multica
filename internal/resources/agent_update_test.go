package resources

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

const (
	updateTestAgentID = "a0000000-0000-4000-8000-000000000001"
	updateTestSkillID = "5c2a0e0e-1111-4222-8333-944444444444"
)

// failingAgentServer answers the agent update with the requested agent,
// fails the write to failPath with a 500, and answers the other env or
// skills write with a 204.
func failingAgentServer(t *testing.T, failPath string) *client.Client {
	t.Helper()
	server := multicatest.Start(t)
	agentPath := "/api/agents/" + updateTestAgentID
	server.Handle("PUT "+agentPath, func(w http.ResponseWriter, r *http.Request) {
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
	})
	for _, writePath := range []string{agentPath + "/env", agentPath + "/skills"} {
		status := http.StatusNoContent
		if writePath == failPath {
			status = http.StatusInternalServerError
		}
		server.AnswerJSON("PUT "+writePath, status, nil)
	}
	return newClient(t, server.URL)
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

// updateAgent runs Update from prior to planned and returns the state it saved
// and whether it failed.
func updateAgent(t *testing.T, c *client.Client, prior, planned agentModel) (agentModel, bool) {
	t.Helper()
	config := planned
	config.Visibility = types.StringNull()
	config.PermissionMode = types.StringNull()
	config.InvocationTargets = types.SetNull(invocationTargetType)
	resp := runUpdate(t, &agentResource{client: c}, &prior, &planned, &config)

	var saved agentModel
	if d := resp.State.Get(t.Context(), &saved); d.HasError() {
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
