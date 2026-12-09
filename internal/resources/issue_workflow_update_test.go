package resources

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestIssueWorkflowUpdate_RenameWithOptionalAttributesUnset_SendsNoDescriptionOrMapping(t *testing.T) {
	//* Given
	c, recorder := newRequestRecorder(t)
	prior := issueWorkflowModel{
		ID:            types.StringValue("wf1"),
		Name:          types.StringValue("old"),
		Description:   types.StringValue("set in the UI"),
		Steps:         types.ListValueMust(issueWorkflowStepType, nil),
		StatusMapping: types.MapNull(types.StringType),
	}
	planned := prior
	planned.Name = types.StringValue("new")
	config := planned
	config.ID = types.StringNull()
	config.Description = types.StringNull()

	//* When
	runUpdate(t, &issueWorkflowResource{client: c}, &prior, &planned, &config)

	//* Then
	// The steps are required, and the server replaces them on every update.
	expectFields(t, recorder, "name", "steps")
}
