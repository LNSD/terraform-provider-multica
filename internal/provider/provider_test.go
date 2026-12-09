package provider

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

func TestProviderSchemaIsValid(t *testing.T) {
	p := New("test")()

	resp := &provider.SchemaResponse{}
	p.Schema(t.Context(), provider.SchemaRequest{}, resp)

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
	var examples []string
	for _, kind := range []string{"resources", "list-resources", "data-sources"} {
		entries, err := os.ReadDir("../../examples/" + kind)
		// No list resource has an example yet.
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if entry.IsDir() {
				examples = append(examples, kind+"/"+entry.Name())
			}
		}
	}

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
