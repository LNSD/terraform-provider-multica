package resources

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestValidateAvatarURL_WithSurroundingSpace_ReturnsError(t *testing.T) {
	//* Given
	avatarURL := types.StringValue(" https://example.com/a.png ")
	var diags diag.Diagnostics

	//* When
	validateAvatarURL(avatarURL, &diags)

	//* Then
	expectAttributeError(t, diags, "avatar_url",
		"The avatar_url is empty or starts or ends with whitespace, which Multica removes. Remove the whitespace, or clear the picture instead of setting it empty.")
}

// newClient returns a client for the server at url.
func newClient(t *testing.T, url string) *client.Client {
	t.Helper()
	c, err := client.New(client.Config{ServerURL: url, Token: "mul_test", WorkspaceID: "w"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// runUpdate calls r.Update with the given prior state, plan and
// configuration, each a model of r, and returns the response: the state it
// saved and its diagnostics.
func runUpdate(t *testing.T, r resource.Resource, prior, planned, config any) resource.UpdateResponse {
	t.Helper()
	ctx := t.Context()
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	s := schemaResp.Schema

	req := resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s},
		State: tfsdk.State{Schema: s},
	}
	diags := req.Plan.Set(ctx, planned)
	diags.Append(req.State.Set(ctx, prior)...)
	configState := tfsdk.State{Schema: s}
	diags.Append(configState.Set(ctx, config)...)
	req.Config = tfsdk.Config{Schema: s, Raw: configState.Raw}
	if diags.HasError() {
		t.Fatalf("building the request: %v", diags)
	}
	// As the framework does, the response starts from the prior state and
	// the planned identity, null here as in a state written before identity.
	identitySchema := idIdentitySchema()
	resp := resource.UpdateResponse{
		State:    tfsdk.State{Schema: s, Raw: req.State.Raw},
		Identity: &tfsdk.ResourceIdentity{Schema: identitySchema, Raw: tftypes.NewValue(identitySchema.Type().TerraformType(ctx), nil)},
	}

	r.Update(ctx, req, &resp)
	return resp
}

// runCreate runs Create for planned and returns the state it saved, null
// when it saved none.
func runCreate(t *testing.T, r resource.ResourceWithIdentity, planned, config any) resource.CreateResponse {
	t.Helper()
	ctx := t.Context()
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	s := schemaResp.Schema

	req := resource.CreateRequest{Plan: tfsdk.Plan{Schema: s}}
	diags := req.Plan.Set(ctx, planned)
	configState := tfsdk.State{Schema: s}
	diags.Append(configState.Set(ctx, config)...)
	req.Config = tfsdk.Config{Schema: s, Raw: configState.Raw}
	if diags.HasError() {
		t.Fatalf("building the request: %v", diags)
	}
	var identityResp resource.IdentitySchemaResponse
	r.IdentitySchema(ctx, resource.IdentitySchemaRequest{}, &identityResp)
	identitySchema := identityResp.IdentitySchema
	resp := resource.CreateResponse{
		State:    tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)},
		Identity: &tfsdk.ResourceIdentity{Schema: identitySchema, Raw: tftypes.NewValue(identitySchema.Type().TerraformType(ctx), nil)},
	}

	r.Create(ctx, req, &resp)
	return resp
}

// runValidateConfig calls r.ValidateConfig on config, a model of r, and
// returns its diagnostics.
func runValidateConfig(t *testing.T, r resource.ResourceWithValidateConfig, config any) diag.Diagnostics {
	t.Helper()
	ctx := t.Context()
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	if diags := state.Set(ctx, config); diags.HasError() {
		t.Fatalf("building the configuration: %v", diags)
	}
	req := resource.ValidateConfigRequest{Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: state.Raw}}

	var resp resource.ValidateConfigResponse
	r.ValidateConfig(ctx, req, &resp)
	return resp.Diagnostics
}

// expectAttributeError fails t unless diags is exactly one error, on the
// attribute name, with the given detail.
func expectAttributeError(t *testing.T, diags diag.Diagnostics, name, detail string) {
	t.Helper()
	if len(diags) != 1 || diags.ErrorsCount() != 1 {
		t.Fatalf("diagnostics = %v, want one error", diags)
	}
	withPath, ok := diags[0].(diag.DiagnosticWithPath)
	if !ok || !withPath.Path().Equal(path.Root(name)) {
		t.Errorf("error = %v, want an attribute error on %s", diags[0], name)
	}
	if got := diags[0].Detail(); got != detail {
		t.Errorf("error detail = %q, want %q", got, detail)
	}
}

// stateString returns the string attribute name of state.
func stateString(t *testing.T, state tfsdk.State, name string) string {
	t.Helper()
	var value types.String
	if diags := state.GetAttribute(t.Context(), path.Root(name), &value); diags.HasError() {
		t.Fatalf("reading %s from the state: %v", name, diags)
	}
	return value.ValueString()
}

// expectWrite fails t unless the first write server received is method on
// path, with a body of exactly the fields want.
func expectWrite(t *testing.T, server *multicatest.Server, method, path string, want ...string) {
	t.Helper()
	for _, request := range server.Requests() {
		if request.Method == http.MethodGet {
			continue
		}
		if request.Method != method || request.Path != path {
			t.Errorf("write = %s %s, want %s %s", request.Method, request.Path, method, path)
		}
		var body map[string]any
		if err := json.Unmarshal(request.Body, &body); err != nil {
			t.Fatalf("decoding the %s %s body: %v", request.Method, request.Path, err)
		}
		got := slices.Sorted(maps.Keys(body))
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("request fields = %v, want %v", got, want)
		}
		return
	}
	t.Errorf("no write received, want %s %s", method, path)
}

// expectOtherWorkspaceRefused checks that an update of state held for another
// workspace failed with that error alone and sent no write.
func expectOtherWorkspaceRefused(t *testing.T, server *multicatest.Server, resp resource.UpdateResponse) {
	t.Helper()
	for _, request := range server.Requests() {
		if request.Method != http.MethodGet {
			t.Errorf("Update() sent %s %s, want no write: it must not change the provider's workspace", request.Method, request.Path)
		}
	}
	if len(resp.Diagnostics) != 1 || !resp.Diagnostics.HasError() {
		t.Fatalf("Update() diagnostics = %v, want one error", resp.Diagnostics)
	}
	if got, want := resp.Diagnostics[0].Summary(), "Resource of another workspace"; got != want {
		t.Errorf("Update() error summary = %q, want %q", got, want)
	}
}

// readNullStateInto reads a state of r's schema, every attribute null, into
// model. A tfsdk tag that names no attribute, or an attribute with no field,
// is an error diagnostic.
func readNullStateInto(t *testing.T, r resource.Resource, model any) diag.Diagnostics {
	t.Helper()
	ctx := t.Context()
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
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
