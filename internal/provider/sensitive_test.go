package provider

import (
	"context"
	"reflect"
	"sort"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/attr/xattr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// A value type that validates itself may quote the value in its diagnostic,
// which Sensitive does not redact (docs/code/tf-attrs-sensitive.md §3).
func TestSchemas_SensitiveAttributes_KeepBaseType(t *testing.T) {
	//* Given
	ctx := t.Context()
	p, ok := New("test")().(*multicaProvider)
	if !ok {
		t.Fatal("New does not return a *multicaProvider")
	}
	schemas := map[string]any{}
	providerResp := &provider.SchemaResponse{}
	p.Schema(ctx, provider.SchemaRequest{}, providerResp)
	schemas["provider"] = providerResp.Schema
	for _, newResource := range p.Resources(ctx) {
		r := newResource()
		metadata := &resource.MetadataResponse{}
		r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "multica"}, metadata)
		resp := &resource.SchemaResponse{}
		r.Schema(ctx, resource.SchemaRequest{}, resp)
		schemas["resource "+metadata.TypeName] = resp.Schema
	}
	for _, newDataSource := range p.DataSources(ctx) {
		d := newDataSource()
		metadata := &datasource.MetadataResponse{}
		d.Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "multica"}, metadata)
		resp := &datasource.SchemaResponse{}
		d.Schema(ctx, datasource.SchemaRequest{}, resp)
		schemas["data source "+metadata.TypeName] = resp.Schema
	}
	for _, newList := range p.ListResources(ctx) {
		l := newList()
		metadata := &resource.MetadataResponse{}
		l.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "multica"}, metadata)
		resp := &list.ListResourceSchemaResponse{}
		l.ListResourceConfigSchema(ctx, list.ListResourceSchemaRequest{}, resp)
		schemas["list resource "+metadata.TypeName] = resp.Schema
	}

	//* When
	violations := sensitiveSchemaViolations(ctx, schemas)

	//* Then
	sort.Strings(violations)
	for _, violation := range violations {
		t.Errorf("%s is Sensitive but its type validates itself and may quote the value; keep the base type (docs/code/tf-attrs-sensitive.md)", violation)
	}
}

func sensitiveSchemaViolations(ctx context.Context, schemas map[string]any) []string {
	var violations []string
	for owner, schema := range schemas {
		violations = append(violations, selfValidatingSensitive(ctx, owner, reflect.ValueOf(schema))...)
	}
	return violations
}

// selfValidatingSensitive returns the paths of the Sensitive attributes
// under object (a schema, or a nested attribute or block object) whose value
// type implements xattr.ValidateableAttribute. The schema packages share no
// exported interface for nesting, so it is walked by method name.
func selfValidatingSensitive(ctx context.Context, prefix string, object reflect.Value) []string {
	var found []string
	for _, children := range []string{"GetAttributes", "GetBlocks"} {
		method := object.MethodByName(children)
		if !method.IsValid() {
			continue
		}
		entries := method.Call(nil)[0]
		for _, name := range entries.MapKeys() {
			child := entries.MapIndex(name)
			if child.Kind() == reflect.Interface {
				child = child.Elem()
			}
			path := prefix + "." + name.String()
			if attribute, ok := child.Interface().(interface {
				IsSensitive() bool
				GetType() attr.Type
			}); ok && attribute.IsSensitive() {
				if _, validates := attribute.GetType().ValueType(ctx).(xattr.ValidateableAttribute); validates {
					found = append(found, path)
				}
			}
			if nested := child.MethodByName("GetNestedObject"); nested.IsValid() {
				found = append(found, selfValidatingSensitive(ctx, path, nested.Call(nil)[0])...)
			}
		}
	}
	return found
}
