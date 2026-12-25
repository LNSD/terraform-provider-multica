package provider

import (
	"context"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

func TestProviderSchema_OfTheProvider_IsValidWithSensitiveToken(t *testing.T) {
	//* Given
	p := New("test")()
	resp := &provider.SchemaResponse{}

	//* When
	p.Schema(t.Context(), provider.SchemaRequest{}, resp)

	//* Then
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema has errors: %v", resp.Diagnostics)
	}
	diags := resp.Schema.ValidateImplementation(t.Context())
	if diags.HasError() {
		t.Fatalf("schema is invalid: %v", diags)
	}
	if !resp.Schema.Attributes["token"].IsSensitive() {
		t.Error("token must be sensitive")
	}
}

// Every object with an example is documented, so it must also be served.
func TestProvider_EveryExampleDirectory_IsRegistered(t *testing.T) {
	//* Given
	ctx := t.Context()
	p, ok := New("test")().(*multicaProvider)
	if !ok {
		t.Fatal("New does not return a *multicaProvider")
	}
	registered := map[string]bool{}
	for _, newResource := range p.Resources(ctx) {
		metadata := &resource.MetadataResponse{}
		newResource().Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "multica"}, metadata)
		registered["resources/"+metadata.TypeName] = true
	}
	for _, newList := range p.ListResources(ctx) {
		metadata := &resource.MetadataResponse{}
		newList().Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "multica"}, metadata)
		registered["list-resources/"+metadata.TypeName] = true
	}
	for _, newDataSource := range p.DataSources(ctx) {
		metadata := &datasource.MetadataResponse{}
		newDataSource().Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "multica"}, metadata)
		registered["data-sources/"+metadata.TypeName] = true
	}

	//* When
	examples := exampleDirectories(t)

	//* Then
	if len(examples) == 0 {
		t.Fatal("found no example directory")
	}
	for _, example := range examples {
		if !registered[example] {
			t.Errorf("examples/%s has no registered object of that name", example)
		}
	}
}

func exampleDirectories(t *testing.T) []string {
	t.Helper()
	var examples []string
	for _, kind := range []string{"resources", "list-resources", "data-sources"} {
		entries, err := os.ReadDir("../../examples/" + kind)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if entry.IsDir() {
				examples = append(examples, kind+"/"+entry.Name())
			}
		}
	}
	return examples
}

// The framework validates every resource, data source and list resource
// schema when it serves the provider schema; today only an acceptance run
// would get that far.
func TestProviderServer_GetProviderSchema_ReportsNoError(t *testing.T) {
	//* Given
	server := providerserver.NewProtocol6(New("test")())()

	//* When
	resp, err := server.GetProviderSchema(t.Context(), &tfprotov6.GetProviderSchemaRequest{})

	//* Then
	if err != nil {
		t.Fatalf("GetProviderSchema() error = %v, want nil", err)
	}
	for _, diagnostic := range resp.Diagnostics {
		if diagnostic.Severity == tfprotov6.DiagnosticSeverityError {
			t.Errorf("GetProviderSchema() reported %q: %s, want no error", diagnostic.Summary, diagnostic.Detail)
		}
	}
}

// Every resource is adoptable through `terraform query`, unless ListResources
// says why not.
func TestProvider_EveryResource_HasAListResource(t *testing.T) {
	//* Given
	ctx := t.Context()
	p, ok := New("test")().(*multicaProvider)
	if !ok {
		t.Fatal("New does not return a *multicaProvider")
	}
	// The singletons and multica_file, as ListResources explains.
	withoutList := map[string]bool{
		"multica_repos":              true,
		"multica_workspace_avatar":   true,
		"multica_workspace_settings": true,
		"multica_system_wakeup":      true,
		"multica_file":               true,
	}

	//* When
	listed := listResourceNames(ctx, p)

	//* Then
	for _, newResource := range p.Resources(ctx) {
		metadata := &resource.MetadataResponse{}
		newResource().Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "multica"}, metadata)
		if !listed[metadata.TypeName] && !withoutList[metadata.TypeName] {
			t.Errorf("resource %s has no list resource, want one", metadata.TypeName)
		}
	}
}

func listResourceNames(ctx context.Context, p *multicaProvider) map[string]bool {
	listed := map[string]bool{}
	for _, newList := range p.ListResources(ctx) {
		metadata := &resource.MetadataResponse{}
		newList().Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "multica"}, metadata)
		listed[metadata.TypeName] = true
	}
	return listed
}
