package resources

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestSquadUpdate_RenameWithOptionalAttributesUnset_SendsOnlyName(t *testing.T) {
	//* Given
	c, recorder := newRequestRecorder(t)
	prior := squadModel{
		ID:                 types.StringValue("s1"),
		Name:               types.StringValue("old"),
		Description:        types.StringValue("set in the UI"),
		Instructions:       types.StringValue("set in the UI"),
		HandoffMode:        types.StringValue("direct"),
		LeaderID:           types.StringValue("a1"),
		AvatarURL:          types.StringNull(),
		Members:            types.SetValueMust(types.ObjectType{AttrTypes: squadMemberAttrTypes}, nil),
		DeletionProtection: types.BoolValue(false),
	}
	planned := prior
	planned.Name = types.StringValue("new")
	config := planned
	config.ID = types.StringNull()
	config.Description = types.StringNull()
	config.Instructions = types.StringNull()
	config.HandoffMode = types.StringNull()
	config.Members = types.SetNull(types.ObjectType{AttrTypes: squadMemberAttrTypes})
	config.DeletionProtection = types.BoolNull()

	//* When
	runUpdate(t, &squadResource{client: c}, &prior, &planned, &config)

	//* Then
	expectFields(t, recorder, "name")
}
