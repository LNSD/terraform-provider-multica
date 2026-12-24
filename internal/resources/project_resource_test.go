package resources

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestProjectResourceModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewProjectResourceResource()

	//* When
	diags := readNullStateInto(t, object, &projectResourceModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("projectResourceModel does not match the schema: %v", diags)
	}
}

func TestProjectResourceUpdate_RelabelWithPositionUnset_DoesNotSendPosition(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	ref := `{"url":"https://github.com/LNSD/infra"}`
	server.AnswerJSON("PUT /api/projects/p1/resources/r1", http.StatusOK, client.ProjectResource{
		ID: "r1", ProjectID: "p1", ResourceType: "github_repo", ResourceRef: []byte(ref), Position: 3,
	})
	c := newClient(t, server.URL)
	prior := projectResourceModel{
		ID:           types.StringValue("r1"),
		ProjectID:    types.StringValue("p1"),
		ResourceType: types.StringValue("github_repo"),
		ResourceRef:  jsontypes.NewNormalizedValue(ref),
		Label:        types.StringValue("old"),
		Position:     types.Int64Value(3),
	}
	planned := prior
	planned.Label = types.StringValue("new")
	config := planned
	config.ID = types.StringNull()
	config.Position = types.Int64Null()

	//* When
	runUpdate(t, &projectResourceResource{client: c}, &prior, &planned, &config)

	//* Then
	expectWrite(t, server, http.MethodPut, "/api/projects/p1/resources/r1", "label", "resource_ref")
}
