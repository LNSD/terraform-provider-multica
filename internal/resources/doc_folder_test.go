package resources

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestDocFolderModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewDocFolderResource()

	//* When
	diags := readNullStateInto(t, object, &docFolderModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("docFolderModel does not match the schema: %v", diags)
	}
}

func TestDocFolderUpdate_MoveFails_StateHoldsRename(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PATCH /api/doc-folders/f1", http.StatusOK, client.DocFolder{ID: "f1", Title: "new"})
	server.AnswerJSON("POST /api/doc-folders/f1/move", http.StatusBadRequest, nil)
	c := newClient(t, server.URL)
	prior := docFolderModel{
		ID:       types.StringValue("f1"),
		Title:    types.StringValue("old"),
		ParentID: types.StringValue(""),
	}
	planned := prior
	planned.Title = types.StringValue("new")
	planned.ParentID = types.StringValue("f0")
	config := planned
	config.ID = types.StringNull()

	//* When
	resp := runUpdate(t, &docFolderResource{client: c}, &prior, &planned, &config)

	//* Then
	state := resp.State
	if !resp.Diagnostics.HasError() {
		t.Error("Update reported no error, want the failed call reported")
	}
	if got := stateString(t, state, "title"); got != "new" {
		t.Errorf("title in state = %q, want the written title new", got)
	}
	if got := stateString(t, state, "parent_id"); got != "" {
		t.Errorf("parent_id in state = %q, want the unmoved top level", got)
	}
}
