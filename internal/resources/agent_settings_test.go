package resources

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestValidateAgentSettings_WithHeredocStarterPrompt_NamesPromptAndSuggestsChomp(t *testing.T) {
	//* Given
	starterType := types.ObjectType{AttrTypes: conversationStarterAttrTypes}
	config := agentModel{
		ConversationStarters: types.ListValueMust(starterType, []attr.Value{
			types.ObjectValueMust(conversationStarterAttrTypes, map[string]attr.Value{
				"label":  types.StringValue("ok"),
				"prompt": types.StringValue("Summarise.\n"),
			}),
		}),
	}
	var diags diag.Diagnostics

	//* When
	validateAgentSettings(t.Context(), config, &diags)

	//* Then
	if len(diags) != 1 || diags.ErrorsCount() != 1 {
		t.Fatalf("diagnostics = %v, want one error", diags)
	}
	wantPath := path.Root("conversation_starters").AtListIndex(0).AtName("prompt")
	if withPath, ok := diags[0].(diag.DiagnosticWithPath); !ok || !withPath.Path().Equal(wantPath) {
		t.Errorf("error = %v, want an attribute error on %s", diags[0], wantPath)
	}
	want := "The prompt starts or ends with whitespace, which Multica removes. Remove it from the configuration. A heredoc ends in a line break, which chomp() removes."
	if got := diags[0].Detail(); got != want {
		t.Errorf("error detail = %q, want %q", got, want)
	}
}

func TestValidateStarterText_WithLabelOverLimit_NamesLabelAndLimit(t *testing.T) {
	//* Given
	label := types.StringValue(strings.Repeat("é", 81))
	starter := path.Root("conversation_starters").AtListIndex(1)

	//* When
	diags := validateStarterText(label, starter, "label", maxConversationStarterLabelLength)

	//* Then
	if len(diags) != 1 {
		t.Fatalf("diagnostics = %v, want one error", diags)
	}
	want := "The label is 81 characters long. Multica accepts at most 80."
	if got := diags[0].Detail(); got != want {
		t.Errorf("error detail = %q, want %q", got, want)
	}
}
