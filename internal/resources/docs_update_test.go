package resources

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestDocUpdate_RenameOnly_SendsNoContent(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PATCH /api/docs/d1", http.StatusOK, client.DocWrite{Doc: client.Doc{DocSummary: client.DocSummary{ID: "d1", Title: "new", Revision: 4}}})
	c := newClient(t, server.URL)
	prior := docModel{
		ID:       types.StringValue("d1"),
		Title:    types.StringValue("old"),
		Content:  types.StringValue("# Body"),
		FolderID: types.StringNull(),
		Revision: types.Int64Value(3),
	}
	planned := prior
	planned.Title = types.StringValue("new")
	config := planned
	config.ID = types.StringNull()
	config.Revision = types.Int64Null()

	//* When
	runUpdate(t, &docResource{client: c}, &prior, &planned, &config)

	//* Then
	// Content sent unchanged would overwrite an edit made since the plan.
	expectWrite(t, server, http.MethodPatch, "/api/docs/d1", "title", "base_revision")
}

func TestDocUpdate_MoveFails_StateHoldsWrittenTitle(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PATCH /api/docs/d1", http.StatusOK, client.DocWrite{Doc: client.Doc{
		DocSummary: client.DocSummary{ID: "d1", Title: "new", Revision: 4},
		Content:    "# Body",
	}})
	server.AnswerJSON("POST /api/docs/d1/move", http.StatusBadRequest, nil)
	c := newClient(t, server.URL)
	prior := docModel{
		ID:       types.StringValue("d1"),
		Title:    types.StringValue("old"),
		Content:  types.StringValue("# Body"),
		FolderID: types.StringValue(""),
		Revision: types.Int64Value(3),
	}
	planned := prior
	planned.Title = types.StringValue("new")
	planned.FolderID = types.StringValue("f1")
	planned.Revision = types.Int64Unknown()
	config := planned
	config.ID = types.StringNull()
	config.Revision = types.Int64Null()

	//* When
	resp := runUpdate(t, &docResource{client: c}, &prior, &planned, &config)
	state := resp.State

	//* Then
	if !resp.Diagnostics.HasError() {
		t.Error("Update reported no error, want the failed call reported")
	}
	if got := stateString(t, state, "title"); got != "new" {
		t.Errorf("title in state = %q, want the written title new", got)
	}
	if got := stateString(t, state, "folder_id"); got != "" {
		t.Errorf("folder_id in state = %q, want the unmoved top level", got)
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
	state := resp.State

	//* Then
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
