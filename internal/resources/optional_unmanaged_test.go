package resources_test

import (
	"context"
	"regexp"
	"sort"
	"strings"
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
	"multica_agent.avatar_url":  "unmanaged when unset; kept out of state because a private URL carries a signature",
	"multica_squad.avatar_url":  "unmanaged when unset; kept out of state because a private URL carries a signature",
	"multica_mcp_server.config": "the server never returns it; set this or config_wo",
	"multica_skill.source_dir":  "local path, not held by the server",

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
	ctx := t.Context()

	//* When
	violations := optionalAttributeViolations(ctx)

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

func optionalAttributeViolations(ctx context.Context) map[string]string {
	violations := map[string]string{}
	for name, attribute := range optionalAttributes(ctx) {
		if hasDefault(attribute) {
			violations[name] = "optional with a Default"
		} else if !attribute.IsComputed() {
			violations[name] = "optional but not Computed"
		}
	}
	return violations
}

// The "Left unset" sentences of docs/code/tf-attrs.md §8, for an optional
// attribute that is unmanaged when unset.
const scalarUnmanagedSentence = "Left unset, Terraform does not manage it, so a change made in Multica is kept"

var collectionUnmanagedSentence = regexp.MustCompile("Left unset[^.;]*, the [a-z]+ on the server (is|are) not managed")

// jsonDocumentAttributes lists the string attributes that hold a JSON
// document, which are described as a collection is.
var jsonDocumentAttributes = map[string]bool{
	"multica_agent.mcp_config":     true,
	"multica_agent.runtime_config": true,
	"multica_issue_view.display":   true,
}

// ownUnsetSentences lists, with the start of its "Left unset" sentence, each
// attribute that needs a sentence of its own, and each one on
// optionalAttributeExceptions that is still unmanaged when unset: an exempt
// attribute missing here is not checked.
var ownUnsetSentences = map[string]string{
	// The three permission attributes are written together.
	"multica_agent.invocation_targets": "Left unset, it follows the permission settings: ",
	"multica_agent.permission_mode":    "Left unset, it follows the other permission settings: ",
	"multica_agent.visibility":         "Left unset, it follows `permission_mode` and `invocation_targets`: ",
	// Multica cannot change a trigger's provider, so there is no change to keep.
	"multica_autopilot_trigger.provider_name": "Left unset, a new trigger is `generic` ",
	// Not Computed, so exempt, but the server's value is kept.
	"multica_agent.avatar_url":                    scalarUnmanagedSentence,
	"multica_squad.avatar_url":                    scalarUnmanagedSentence,
	"multica_agent.custom_env_wo":                 "Left unset and without `custom_env`, the variables on the server are not managed",
	"multica_agent.mcp_config_wo":                 "Left unset and without `mcp_config`, the configuration on the server is not managed",
	"multica_autopilot_trigger.signing_secret_wo": "Left unset, the secret on the server is not managed",
}

// TestResourceSchemas_UnmanagedAttributes_SayLeftUnset checks rule tf-attrs
// §8: the description of an optional attribute that is unmanaged when unset
// says so, in the one wording for its kind.
func TestResourceSchemas_UnmanagedAttributes_SayLeftUnset(t *testing.T) {
	//* Given
	ctx := t.Context()

	//* When
	optional := optionalAttributes(ctx)

	//* Then
	for name, attribute := range optional {
		own, hasOwn := ownUnsetSentences[name]
		_, exempt := optionalAttributeExceptions[name]
		if exempt && !hasOwn {
			continue
		}

		description := attribute.GetDescription()
		switch {
		case hasOwn:
			if !strings.Contains(description, own) {
				t.Errorf("the description of %s lacks %q: %q", name, own, description)
			}
		case isCollection(attribute) || jsonDocumentAttributes[name]:
			if !collectionUnmanagedSentence.MatchString(description) {
				t.Errorf("the description of %s does not match %q (docs/code/tf-attrs.md §8): %q", name, collectionUnmanagedSentence, description)
			}
		default:
			if !strings.Contains(description, scalarUnmanagedSentence) {
				t.Errorf("the description of %s lacks %q (docs/code/tf-attrs.md §8): %q", name, scalarUnmanagedSentence, description)
			}
		}
	}
	for name := range ownUnsetSentences {
		if _, found := optional[name]; !found {
			t.Errorf("ownUnsetSentences names %s, which is not an optional attribute; remove it", name)
		}
	}
}

// optionalAttributes returns every optional attribute of the provider's
// resources, keyed "<resource type>.<attribute path>".
func optionalAttributes(ctx context.Context) map[string]schema.Attribute {
	multica := multicaprovider.New("test")()

	var providerMetadata provider.MetadataResponse
	multica.Metadata(ctx, provider.MetadataRequest{}, &providerMetadata)

	optional := map[string]schema.Attribute{}
	for _, newResource := range multica.Resources(ctx) {
		r := newResource()

		var metadata resource.MetadataResponse
		r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: providerMetadata.TypeName}, &metadata)

		var schemaResponse resource.SchemaResponse
		r.Schema(ctx, resource.SchemaRequest{}, &schemaResponse)

		collectOptional(metadata.TypeName, schemaResponse.Schema.Attributes, optional)
	}
	return optional
}

// collectOptional records every optional attribute in attributes under
// "<prefix>.<name>", nested attributes included.
func collectOptional(prefix string, attributes map[string]schema.Attribute, optional map[string]schema.Attribute) {
	for name, attribute := range attributes {
		path := prefix + "." + name
		if attribute.IsOptional() {
			optional[path] = attribute
		}
		if nested, isNested := attribute.(schema.NestedAttribute); isNested {
			object, isResourceObject := nested.GetNestedObject().(schema.NestedAttributeObject)
			if !isResourceObject {
				panic(path + ": nested object is not a resource schema.NestedAttributeObject")
			}
			collectOptional(path, object.Attributes, optional)
		}
	}
}

// isCollection reports whether attribute is a list, a set or a map.
func isCollection(attribute schema.Attribute) bool {
	switch attribute.(type) {
	case schema.ListAttribute, schema.SetAttribute, schema.MapAttribute,
		schema.ListNestedAttribute, schema.SetNestedAttribute, schema.MapNestedAttribute:
		return true
	}
	return false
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
