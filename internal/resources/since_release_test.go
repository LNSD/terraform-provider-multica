package resources

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// TestSinceAttributesNameTheirRelease checks that each attribute backed by a
// client field marked //upstream:since tells the user, in its description,
// which Multica release it needs. Add a row when a new such attribute appears.
func TestSinceAttributesNameTheirRelease(t *testing.T) {
	cases := []struct {
		resource  resource.Resource
		attribute string
		since     string
	}{
		{NewAgentResource(), "tool_details_visibility", client.ToolDetailsVisibilitySince.Original()},
		{NewSquadResource(), "handoff_mode", client.SquadHandoffModeSince.Original()},
	}
	for _, c := range cases {
		var resp resource.SchemaResponse
		c.resource.Schema(t.Context(), resource.SchemaRequest{}, &resp)
		attribute, ok := resp.Schema.Attributes[c.attribute].(schema.StringAttribute)
		if !ok {
			t.Errorf("%s: no string attribute", c.attribute)
			continue
		}
		want := "Requires Multica " + c.since + " or later."
		if !strings.Contains(attribute.Description, want) {
			t.Errorf("%s: description %q lacks %q", c.attribute, attribute.Description, want)
		}
	}
}
