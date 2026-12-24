package resources

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestReposDelete_WithStateOfAnotherWorkspace_WritesNothing(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	repos := &reposResource{client: newClient(t, server.URL)}
	var schemaResp resource.SchemaResponse
	repos.Schema(t.Context(), resource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	diags := state.Set(t.Context(), &reposModel{ID: types.StringValue("ws-a"), Repos: []repoModel{}})
	if diags.HasError() {
		t.Fatalf("state.Set() = %v", diags)
	}
	resp := resource.DeleteResponse{State: state}

	//* When
	repos.Delete(t.Context(), resource.DeleteRequest{State: state}, &resp)

	//* Then
	for _, request := range server.Requests() {
		if request.Method != http.MethodGet {
			t.Errorf("Delete() sent %s %s, want no write: it must not clear the provider's workspace", request.Method, request.Path)
		}
	}
	if !resp.Diagnostics.HasError() {
		t.Errorf("Delete() diagnostics = %v, want an error", resp.Diagnostics)
	}
}

func TestReposDelete_WhenServerAnswers404_Succeeds(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PUT /api/workspaces/w", http.StatusNotFound, nil)
	object := &reposResource{client: newClient(t, server.URL)}
	var schemaResp resource.SchemaResponse
	object.Schema(t.Context(), resource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	diags := state.Set(t.Context(), &reposModel{ID: types.StringValue("w"), Repos: []repoModel{}})
	if diags.HasError() {
		t.Fatalf("state.Set() = %v", diags)
	}
	resp := resource.DeleteResponse{State: state}

	//* When
	object.Delete(t.Context(), resource.DeleteRequest{State: state}, &resp)

	//* Then
	if len(resp.Diagnostics) != 0 {
		t.Errorf("Delete() diagnostics = %v, want none", resp.Diagnostics)
	}
	puts := 0
	for _, request := range server.Requests() {
		if request.Method == http.MethodPut && request.Path == "/api/workspaces/w" {
			puts++
		}
	}
	if puts != 1 {
		t.Errorf("Delete() sent %d PUT /api/workspaces/w, want 1", puts)
	}
}

func TestReposDelete_WhenServerAnswers403_ReturnsError(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PUT /api/workspaces/w", http.StatusForbidden, nil)
	object := &reposResource{client: newClient(t, server.URL)}
	var schemaResp resource.SchemaResponse
	object.Schema(t.Context(), resource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	diags := state.Set(t.Context(), &reposModel{ID: types.StringValue("w"), Repos: []repoModel{}})
	if diags.HasError() {
		t.Fatalf("state.Set() = %v", diags)
	}
	resp := resource.DeleteResponse{State: state}

	//* When
	object.Delete(t.Context(), resource.DeleteRequest{State: state}, &resp)

	//* Then
	if len(resp.Diagnostics) != 1 || !resp.Diagnostics.HasError() {
		t.Fatalf("Delete() diagnostics = %v, want one error", resp.Diagnostics)
	}
	if got, want := resp.Diagnostics[0].Summary(), "Unable to remove repositories"; got != want {
		t.Errorf("Delete() error summary = %q, want %q", got, want)
	}
}

func TestReposUpdate_WithStateOfAnotherWorkspace_WritesNothing(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/workspaces/w", http.StatusOK, client.Workspace{ID: "w"})
	object := &reposResource{client: newClient(t, server.URL)}
	prior := reposModel{ID: types.StringValue("ws-a"), Repos: []repoModel{}}
	planned := reposModel{ID: types.StringValue("ws-a"), Repos: []repoModel{{URL: types.StringValue("https://example.com/a.git"), Description: types.StringValue("A")}}}

	//* When
	resp := runUpdate(t, object, &prior, &planned, &planned)

	//* Then
	expectOtherWorkspaceRefused(t, server, resp)
}

func TestReposModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewReposResource()

	//* When
	diags := readNullStateInto(t, object, &reposModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("reposModel does not match the schema: %v", diags)
	}
}
