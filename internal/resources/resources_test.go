package resources

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// requestRecorder, used by the <resource>_update_test.go files, is a Multica server that records the body of the first
// write it receives and answers every request with an empty object.
type requestRecorder struct {
	body map[string]any
}

// newRequestRecorder starts a requestRecorder and returns a client for it.
func newRequestRecorder(t *testing.T) (*client.Client, *requestRecorder) {
	t.Helper()
	recorder := &requestRecorder{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && recorder.body == nil {
			if err := json.NewDecoder(r.Body).Decode(&recorder.body); err != nil {
				t.Errorf("decoding the %s %s body: %v", r.Method, r.URL.Path, err)
			}
		}
		_, _ = w.Write([]byte("{}"))
	}))
	t.Cleanup(server.Close)
	c, err := client.New(client.Config{ServerURL: server.URL, Token: "mul_test", WorkspaceID: "w"})
	if err != nil {
		t.Fatal(err)
	}
	return c, recorder
}

// fields returns the names of the recorded body's fields, sorted.
func (r *requestRecorder) fields() []string {
	names := []string{}
	for name := range r.body {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// runUpdate calls r.Update with the given prior state, plan and
// configuration, each a model of r. Its diagnostics are ignored: the server
// answers with an empty object, which the tests do not look at.
func runUpdate(t *testing.T, r resource.Resource, prior, planned, config any) {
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
}

// expectFields fails t unless the recorded body has exactly the fields want.
func expectFields(t *testing.T, recorder *requestRecorder, want ...string) {
	t.Helper()
	slices.Sort(want)
	if got := recorder.fields(); !slices.Equal(got, want) {
		t.Errorf("request fields = %v, want %v", got, want)
	}
}
