package resources

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestIssueWorkflowUpdate_RenameWithOptionalAttributesUnset_SendsNoDescriptionOrMapping(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PATCH /api/issue-workflows/wf1", http.StatusOK, client.IssueWorkflow{ID: "wf1", Name: "new"})
	c := newClient(t, server.URL)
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
	expectWrite(t, server, http.MethodPatch, "/api/issue-workflows/wf1", "name", "steps")
}
