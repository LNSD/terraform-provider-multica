package resources_test

import (
	"context"
	"sort"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"

	multicaprovider "github.com/LNSD/terraform-provider-multica/internal/provider"
)

// optionalAttributeExceptions lists the optional attributes that may have a
// Default or lack Computed, which rule tf-attrs §4 otherwise forbids. The key
// is "<resource type>.<attribute path>"; the value says why it is exempt.
var optionalAttributeExceptions = map[string]string{
	// Terraform-only settings: the server does not hold them.
	"multica_agent.deletion_protection":            "Terraform-only setting",
	"multica_autopilot.deletion_protection":        "Terraform-only setting",
	"multica_project.deletion_protection":          "Terraform-only setting",
	"multica_squad.deletion_protection":            "Terraform-only setting",
	"multica_workspace_member.deletion_protection": "Terraform-only setting",

	// Write-only attributes and their version: never read back.
	"multica_agent.custom_env_wo":                         "write-only",
	"multica_agent.custom_env_wo_version":                 "version of a write-only attribute",
	"multica_agent.mcp_config_wo":                         "write-only",
	"multica_agent.mcp_config_wo_version":                 "version of a write-only attribute",
	"multica_autopilot_trigger.signing_secret_wo":         "write-only",
	"multica_autopilot_trigger.signing_secret_wo_version": "version of a write-only attribute",
	"multica_mcp_server.config_wo":                        "write-only",
	"multica_mcp_server.config_wo_version":                "version of a write-only attribute",

	// Set once: a change replaces the object.
	"multica_label.resource_type":           "replaces the label on change",
	"multica_issue_view.definition_version": "replaces the view on change",
	"multica_issue_view.scope_id":           "replaces the view on change",

	// Kind-conditional: required or forbidden by another attribute.
	"multica_property.options":                  "required or forbidden by the property type",
	"multica_autopilot_trigger.cron_expression": "required or forbidden by the trigger kind",
	"multica_workspace_member.project_ids":      "required or forbidden by the role",

	// Nested in a collection the configuration owns whole.
	"multica_squad.members.role":                      "managed with the members set",
	"multica_agent.invocation_targets.id":             "nested in a collection the configuration owns whole",
	"multica_autopilot_trigger.event_filters.actions": "nested in a collection the configuration owns whole",

	// Other documented exceptions.
	"multica_autopilot.assignee_type": "paired with the required assignee_id",
	"multica_agent.avatar_url":        "unmanaged when unset; kept out of state because a private URL carries a signature",
	"multica_squad.avatar_url":        "unmanaged when unset; kept out of state because a private URL carries a signature",
	"multica_mcp_server.config":       "the server never returns it; set this or config_wo",
	"multica_skill.source_dir":        "local path, not held by the server",

	// Open fixes: the reason is the issue that fixes the attribute.
	"multica_issue_view.scope_variant":             "GAIA-82: found by this test, no fix issue yet",
	"multica_issue_workflow.status_mapping":        "GAIA-82: found by this test, no fix issue yet",
	"multica_issue_workflow.steps.back_status_key": "GAIA-82: found by this test, no fix issue yet",
	"multica_issue_workflow.steps.handler":         "GAIA-82: found by this test, no fix issue yet",
	"multica_issue_workflow.steps.handler.id":      "GAIA-82: found by this test, no fix issue yet",
	"multica_issue_workflow.steps.instructions":    "GAIA-82: found by this test, no fix issue yet",
	"multica_issue_workflow.steps.next_status_key": "GAIA-82: found by this test, no fix issue yet",
	"multica_project.workflow_status_mapping":      "GAIA-82: found by this test, no fix issue yet",
	"multica_project_resource.label":               "GAIA-82: found by this test, no fix issue yet",
}

// TestResourceSchemas_OptionalAttributes_AreUnmanagedWhenUnset checks rule
// tf-attrs §4: an optional attribute is Computed and has no Default, so
// leaving it out of the configuration keeps what the server holds.
func TestResourceSchemas_OptionalAttributes_AreUnmanagedWhenUnset(t *testing.T) {
	//* Given
	ctx := context.Background()
	multica := multicaprovider.New("test")()

	var providerMetadata provider.MetadataResponse
	multica.Metadata(ctx, provider.MetadataRequest{}, &providerMetadata)

	//* When
	violations := map[string]string{}
	for _, newResource := range multica.Resources(ctx) {
		r := newResource()

		var metadata resource.MetadataResponse
		r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: providerMetadata.TypeName}, &metadata)

		var schemaResponse resource.SchemaResponse
		r.Schema(ctx, resource.SchemaRequest{}, &schemaResponse)

		collectViolations(metadata.TypeName, schemaResponse.Schema.Attributes, violations)
	}

	//* Then
	var unexpected []string
	for name, problem := range violations {
		if _, exempt := optionalAttributeExceptions[name]; !exempt {
			unexpected = append(unexpected, name+": "+problem)
		}
	}
	sort.Strings(unexpected)
	for _, line := range unexpected {
		t.Errorf("%s; make it Computed without a Default (docs/code/tf-attrs.md §4) or add it to optionalAttributeExceptions with a reason", line)
	}

	for name, reason := range optionalAttributeExceptions {
		if reason == "" {
			t.Errorf("exception %s has no reason", name)
		}
		if _, found := violations[name]; !found {
			t.Errorf("exception %s matches no violating attribute; remove it", name)
		}
	}
}

// collectViolations records, under "<prefix>.<name>", every optional
// attribute in attributes that has a Default or is not Computed, and descends
// into nested attributes.
func collectViolations(prefix string, attributes map[string]schema.Attribute, violations map[string]string) {
	for name, attribute := range attributes {
		path := prefix + "." + name

		if attribute.IsOptional() {
			if hasDefault(attribute) {
				violations[path] = "optional with a Default"
			} else if !attribute.IsComputed() {
				violations[path] = "optional but not Computed"
			}
		}

		nested, isNested := attribute.(schema.NestedAttribute)
		if !isNested {
			continue
		}
		object, isResourceObject := nested.GetNestedObject().(schema.NestedAttributeObject)
		if !isResourceObject {
			panic(path + ": nested object is not a resource schema.NestedAttributeObject")
		}
		collectViolations(path, object.Attributes, violations)
	}
}

// hasDefault reports whether attribute sets a Default. Each attribute type has
// its own Default field, so the check switches on the type.
func hasDefault(attribute schema.Attribute) bool {
	switch a := attribute.(type) {
	case schema.StringAttribute:
		return a.Default != nil
	case schema.BoolAttribute:
		return a.Default != nil
	case schema.Int64Attribute:
		return a.Default != nil
	case schema.Int32Attribute:
		return a.Default != nil
	case schema.Float64Attribute:
		return a.Default != nil
	case schema.Float32Attribute:
		return a.Default != nil
	case schema.NumberAttribute:
		return a.Default != nil
	case schema.ListAttribute:
		return a.Default != nil
	case schema.SetAttribute:
		return a.Default != nil
	case schema.MapAttribute:
		return a.Default != nil
	case schema.ObjectAttribute:
		return a.Default != nil
	case schema.DynamicAttribute:
		return a.Default != nil
	case schema.ListNestedAttribute:
		return a.Default != nil
	case schema.SetNestedAttribute:
		return a.Default != nil
	case schema.MapNestedAttribute:
		return a.Default != nil
	case schema.SingleNestedAttribute:
		return a.Default != nil
	}
	return false
}
