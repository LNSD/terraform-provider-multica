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
