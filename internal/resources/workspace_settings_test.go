package resources

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestWorkspaceSettingsDelete_WithWorkspaceInState_WarnsAndSendsNothing(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	object := &workspaceSettingsResource{client: newClient(t, server.URL)}
	var schemaResp resource.SchemaResponse
	object.Schema(t.Context(), resource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	diags := state.Set(t.Context(), &workspaceSettingsModel{ID: types.StringValue("w")})
	if diags.HasError() {
		t.Fatalf("state.Set() = %v", diags)
	}
	resp := resource.DeleteResponse{State: state}

	//* When
	object.Delete(t.Context(), resource.DeleteRequest{State: state}, &resp)

	//* Then
	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("Delete() sent %d requests, want none", len(requests))
	}
	if resp.Diagnostics.HasError() || resp.Diagnostics.WarningsCount() != 1 {
		t.Fatalf("Delete() diagnostics = %v, want one warning", resp.Diagnostics)
	}
	warning := resp.Diagnostics.Warnings()[0]
	if want := "Workspace settings left unchanged in Multica"; warning.Summary() != want {
		t.Errorf("Delete() warning summary = %q, want %q", warning.Summary(), want)
	}
	if want := `workspace "w"`; !strings.Contains(warning.Detail(), want) {
		t.Errorf("Delete() warning detail = %q, want it to contain %q", warning.Detail(), want)
	}
}

func TestWorkspaceSettingsModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewWorkspaceSettingsResource()

	//* When
	diags := readNullStateInto(t, object, &workspaceSettingsModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("workspaceSettingsModel does not match the schema: %v", diags)
	}
}
