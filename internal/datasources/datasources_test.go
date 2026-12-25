package datasources

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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

// assertLookupError checks that diagnostics holds exactly one error, on the
// name attribute, with the given summary and detail.
func assertLookupError(t *testing.T, diagnostics diag.Diagnostics, summary, detail string) {
	t.Helper()
	want := diag.Diagnostics{diag.NewAttributeErrorDiagnostic(path.Root("name"), summary, detail)}
	if !diagnostics.Equal(want) {
		t.Errorf("diagnostics = %v, want %v", diagnostics, want)
	}
}

// configureLookup points d at server and returns a read request that sets
// the given string attributes and leaves every other one null.
func configureLookup(t *testing.T, d datasource.DataSourceWithConfigure, server *multicatest.Server, set map[string]string) datasource.ReadRequest {
	t.Helper()
	ctx := t.Context()
	multicaClient, err := client.New(client.Config{ServerURL: server.URL, Token: "mul_test", WorkspaceID: "w"})
	if err != nil {
		t.Fatal(err)
	}
	var configureResp datasource.ConfigureResponse
	d.Configure(ctx, datasource.ConfigureRequest{ProviderData: multicaClient}, &configureResp)
	if configureResp.Diagnostics.HasError() {
		t.Fatalf("Configure() reported %v; want no error", configureResp.Diagnostics)
	}

	state := nullState(t, d)
	attributes := map[string]tftypes.Value{}
	if err := state.Raw.As(&attributes); err != nil {
		t.Fatal(err)
	}
	for name, value := range set {
		attributes[name] = tftypes.NewValue(tftypes.String, value)
	}
	return datasource.ReadRequest{Config: tfsdk.Config{Schema: state.Schema, Raw: tftypes.NewValue(state.Raw.Type(), attributes)}}
}

// readNullStateInto reads a state of d's schema, every attribute null, into
// model. A tfsdk tag that names no attribute, or an attribute with no field,
// is an error diagnostic.
func readNullStateInto(t *testing.T, d datasource.DataSource, model any) diag.Diagnostics {
	t.Helper()
	state := nullState(t, d)
	return state.Get(t.Context(), model)
}

// nullState returns a state of d's schema with every attribute null.
func nullState(t *testing.T, d datasource.DataSource) tfsdk.State {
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
	return tfsdk.State{Schema: s, Raw: tftypes.NewValue(object, attributes)}
}

// assertNull checks that a data source reads a value Multica does not hold
// as null, never "".
func assertNull(t *testing.T, attribute string, got types.String) {
	t.Helper()
	if !got.IsNull() {
		t.Errorf("%s = %s; want null", attribute, got)
	}
}

func TestStringOrNull_WithEmptyString_ReadsNull(t *testing.T) {
	//* Given
	input := ""

	//* When
	got := stringOrNull(input)

	//* Then
	assertNull(t, "stringOrNull(\"\")", got)
}

// TestDataSources_Source_ReadStringsOnlyThroughStringOrNull holds the rule
// over every data source model, present and future: a model reads a string
// from Multica only through stringOrNull or stringPointerOrNull, so no
// attribute reads as "" for a value Multica does not hold.
func TestDataSources_Source_ReadStringsOnlyThroughStringOrNull(t *testing.T) {
	//* Given
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}

	//* When
	calls := stringValueCalls(t, files)

	//* Then
	if len(calls) > 0 {
		t.Errorf("types.StringValue or types.StringPointerValue used at %v; want stringOrNull or stringPointerOrNull", calls)
	}
}

func stringValueCalls(t *testing.T, files []string) []string {
	t.Helper()
	var calls []string
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if fn, ok := node.(*ast.FuncDecl); ok && (fn.Name.Name == "stringOrNull" || fn.Name.Name == "stringPointerOrNull") {
				return false
			}
			sel, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "types" && (sel.Sel.Name == "StringValue" || sel.Sel.Name == "StringPointerValue") {
				calls = append(calls, fset.Position(sel.Pos()).String())
			}
			return true
		})
	}
	return calls
}

func TestMemberDataSources_OldNames_AreDeprecated(t *testing.T) {
	//* Given
	ctx := t.Context()
	objects := map[string]datasource.DataSource{
		"multica_workspace_member":  NewWorkspaceMemberDataSource(),
		"multica_workspace_members": NewWorkspaceMembersDataSource(),
		"multica_member":            NewMemberDataSource(),
		"multica_members":           NewMembersDataSource(),
	}

	//* When
	deprecated := dataSourceDeprecations(ctx, objects)

	//* Then
	want := map[string]bool{"multica_workspace_member": false, "multica_workspace_members": false, "multica_member": true, "multica_members": true}
	if !maps.Equal(deprecated, want) {
		t.Errorf("deprecated = %v, want %v", deprecated, want)
	}
}

func dataSourceDeprecations(ctx context.Context, objects map[string]datasource.DataSource) map[string]bool {
	deprecated := map[string]bool{}
	for name, object := range objects {
		var resp datasource.SchemaResponse
		object.Schema(ctx, datasource.SchemaRequest{}, &resp)
		deprecated[name] = resp.Schema.DeprecationMessage != ""
	}
	return deprecated
}
