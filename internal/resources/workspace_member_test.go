package resources

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestWorkspaceMemberModifyPlan_DestroyOfTokensOwnUser_FailsPlan(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/me", http.StatusOK, map[string]string{"id": "u1"})
	object := &workspaceMemberResource{client: newClient(t, server.URL)}
	var schemaResp resource.SchemaResponse
	object.Schema(t.Context(), resource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	diags := state.Set(t.Context(), &workspaceMemberModel{
		Email:      types.StringValue("me@example.com"),
		Role:       types.StringValue(string(client.RoleOwner)),
		ProjectIDs: types.SetNull(types.StringType),
		Status:     types.StringValue(workspaceMemberJoined),
		MemberID:   types.StringValue("m1"),
		UserID:     types.StringValue("u1"),
	})
	if diags.HasError() {
		t.Fatalf("state.Set() = %v", diags)
	}
	// A null plan is a destroy.
	destroyed := tfsdk.Plan{Schema: state.Schema, Raw: tftypes.NewValue(state.Schema.Type().TerraformType(t.Context()), nil)}
	req := resource.ModifyPlanRequest{State: state, Plan: destroyed}
	resp := resource.ModifyPlanResponse{Plan: destroyed}

	//* When
	object.ModifyPlan(t.Context(), req, &resp)

	//* Then
	errs := resp.Diagnostics.Errors()
	if want := "Cannot remove the token's own user"; len(errs) != 1 || errs[0].Summary() != want {
		t.Errorf("ModifyPlan() errors = %v, want only %q", errs, want)
	}
}

func TestWorkspaceMemberModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewWorkspaceMemberResource()

	//* When
	diags := readNullStateInto(t, object, &workspaceMemberModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("workspaceMemberModel does not match the schema: %v", diags)
	}
}
