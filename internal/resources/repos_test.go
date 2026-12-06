package resources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func TestReposDelete_WithStateOfAnotherWorkspace_WritesNothing(t *testing.T) {
	//* Given
	writes := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writes++
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	multicaClient, err := client.New(client.Config{ServerURL: server.URL, Token: "mul_test", WorkspaceID: "ws-b"})
	if err != nil {
		t.Fatalf("client.New() error = %v, want nil", err)
	}
	repos := &reposResource{client: multicaClient}
	var schemaResp resource.SchemaResponse
	repos.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	diags := state.Set(context.Background(), &reposModel{ID: types.StringValue("ws-a"), Repos: []repoModel{}})
	if diags.HasError() {
		t.Fatalf("state.Set() = %v", diags)
	}
	resp := resource.DeleteResponse{State: state}

	//* When
	repos.Delete(context.Background(), resource.DeleteRequest{State: state}, &resp)

	//* Then
	if writes != 0 {
		t.Errorf("Delete() sent %d writes, want 0: it must not clear the provider's workspace", writes)
	}
	if !resp.Diagnostics.HasError() {
		t.Errorf("Delete() diagnostics = %v, want an error", resp.Diagnostics)
	}
}
