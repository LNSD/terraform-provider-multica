package resources

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestDocUpdate_RenameOnly_SendsNoContent(t *testing.T) {
	//* Given
	c, recorder := newRequestRecorder(t)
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
	expectFields(t, recorder, "title", "base_revision")
}

func TestDocUpdate_MoveFails_StateHoldsWrittenTitle(t *testing.T) {
	//* Given
	c := newSecondCallFailingServer(t, map[string]string{
		"PATCH /api/docs/d1": `{"id":"d1","title":"new","content":"# Body","revision":4}`,
	})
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
	state := runUpdate(t, &docResource{client: c}, &prior, &planned, &config).State

	//* Then
	if got := stateString(t, state, "title"); got != "new" {
		t.Errorf("title in state = %q, want the written title new", got)
	}
	if got := stateString(t, state, "folder_id"); got != "" {
		t.Errorf("folder_id in state = %q, want the unmoved top level", got)
	}
}

func TestDocFolderUpdate_MoveFails_StateHoldsRename(t *testing.T) {
	//* Given
	c := newSecondCallFailingServer(t, map[string]string{
		"PATCH /api/doc-folders/f1": `{"id":"f1","title":"new"}`,
	})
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
	state := runUpdate(t, &docFolderResource{client: c}, &prior, &planned, &config).State

	//* Then
	if got := stateString(t, state, "title"); got != "new" {
		t.Errorf("title in state = %q, want the written title new", got)
	}
	if got := stateString(t, state, "parent_id"); got != "" {
		t.Errorf("parent_id in state = %q, want the unmoved top level", got)
	}
}
