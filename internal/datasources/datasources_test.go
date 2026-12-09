package datasources

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

type namedItem struct {
	Name string
}

// findOneLookup uses a kind whose plural is irregular, so the diagnostic
// must name "issue statuses", not "issue statuss".
var findOneLookup = lookup{
	Attribute: "name",
	Kind:      "issue status",
	Plural:    "issue statuses",
	Value:     "Done",
}

func matchName(name string) func(namedItem) bool {
	return func(item namedItem) bool { return item.Name == name }
}

func TestFindOne_WithOneMatch_ReturnsIt(t *testing.T) {
	//* Given
	items := []namedItem{{Name: "Todo"}, {Name: "Done"}}
	var diagnostics diag.Diagnostics

	//* When
	got, ok := findOne(items, matchName("Done"), findOneLookup, &diagnostics)

	//* Then
	if !ok || got.Name != "Done" {
		t.Fatalf("findOne() = %+v, %t; want Done, true", got, ok)
	}
	if diagnostics.HasError() {
		t.Fatalf("findOne() reported %v; want no error", diagnostics)
	}
}

func TestFindOne_WithNoMatch_ReportsNotFound(t *testing.T) {
	//* Given
	items := []namedItem{{Name: "Todo"}}
	var diagnostics diag.Diagnostics

	//* When
	_, ok := findOne(items, matchName("Done"), findOneLookup, &diagnostics)

	//* Then
	if ok {
		t.Fatal("findOne() found an item; want none")
	}
	assertSummary(t, diagnostics, "No issue status found")
}

func TestFindOne_WithSeveralMatches_ReportsThemWithTheIrregularPlural(t *testing.T) {
	//* Given
	items := []namedItem{{Name: "Done"}, {Name: "Done"}}
	var diagnostics diag.Diagnostics

	//* When
	_, ok := findOne(items, matchName("Done"), findOneLookup, &diagnostics)

	//* Then
	if ok {
		t.Fatal("findOne() picked one of several matches; want none")
	}
	assertSummary(t, diagnostics, "Several issue statuses found")
}

// assertSummary checks that diagnostics holds exactly one error with the
// given summary.
func assertSummary(t *testing.T, diagnostics diag.Diagnostics, summary string) {
	t.Helper()
	if len(diagnostics) != 1 {
		t.Fatalf("got %d diagnostics; want 1", len(diagnostics))
	}
	if got := diagnostics[0].Summary(); got != summary {
		t.Fatalf("summary = %q; want %q", got, summary)
	}
}

// readNullStateInto reads a state of d's schema, every attribute null, into
// model. A tfsdk tag that names no attribute, or an attribute with no field,
// is an error diagnostic.
func readNullStateInto(t *testing.T, d datasource.DataSource, model any) diag.Diagnostics {
	t.Helper()
	ctx := t.Context()
	var schemaResp datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	s := schemaResp.Schema
	object, ok := s.Type().TerraformType(ctx).(tftypes.Object)
	if !ok {
		t.Fatalf("schema type = %T, want tftypes.Object", s.Type().TerraformType(ctx))
	}
	attributes := map[string]tftypes.Value{}
	for name, attributeType := range object.AttributeTypes {
		attributes[name] = tftypes.NewValue(attributeType, nil)
	}
	state := tfsdk.State{Schema: s, Raw: tftypes.NewValue(object, attributes)}
	return state.Get(ctx, model)
}
