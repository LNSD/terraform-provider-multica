// Package resources implements the Multica Terraform resources, one file per
// resource.
package resources

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	listschema "github.com/hashicorp/terraform-plugin-framework/list/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// heredocHint follows surroundingSpaceDetail for a text usually written as a
// heredoc, whose trailing line break is easy to miss.
const heredocHint = " A heredoc ends in a line break, which chomp() removes."

// hexColorPattern is the form the server stores a color in. The server also
// accepts upper case and a missing "#", but returns the normalised form, so
// any other spelling would show a change on every plan.
var hexColorPattern = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// providerClient returns the client the provider passed to a resource's
// Configure. It returns nil, with no error, before the provider itself is
// configured.
func providerClient(providerData any, diags *diag.Diagnostics) *client.Client {
	if providerData == nil {
		return nil
	}
	multicaClient, ok := providerData.(*client.Client)
	if !ok {
		diags.AddError(
			"Unexpected provider data",
			fmt.Sprintf("The resource expected a *client.Client and got %T. This is a bug in the provider; please report it.", providerData),
		)
		return nil
	}
	return multicaClient
}

// hasSurroundingSpace reports whether value starts or ends with whitespace.
// The server trims such values, so the state would never match the
// configuration.
func hasSurroundingSpace(value string) bool {
	return strings.TrimSpace(value) != value
}

// surroundingSpaceDetail is the detail of the error on a value
// hasSurroundingSpace rejects. subject names it: with the quoted value when
// that is short, such as `name "x "`, and alone for a long text, such as
// "description".
func surroundingSpaceDetail(subject string) string {
	return fmt.Sprintf("The %s starts or ends with whitespace, which Multica removes. Remove it from the configuration.", subject)
}

// lengthRangeDetail is the detail of the error on a value that is empty or
// longer than maximum characters. subject names it, such as "name".
func lengthRangeDetail(subject string, length, maximum int) string {
	return fmt.Sprintf("The %s is %d characters long. Multica accepts 1 to %d.", subject, length, maximum)
}

// lengthLimitDetail is the detail of the error on a value that may be empty
// and is longer than maximum characters. subject names it, such as
// "description".
func lengthLimitDetail(subject string, length, maximum int) string {
	return fmt.Sprintf("The %s is %d characters long. Multica accepts at most %d.", subject, length, maximum)
}

// isKnown reports whether a value is set: neither null nor unknown.
func isKnown(value attr.Value) bool {
	return !value.IsNull() && !value.IsUnknown()
}

// validateAvatarURL rejects an avatar_url Multica would change: it trims the
// URL and treats an empty one as unset, so either would never match the
// state. The value is sensitive, so it is not quoted.
func validateAvatarURL(value types.String, diags *diag.Diagnostics) {
	if !isKnown(value) {
		return
	}
	avatarURL := value.ValueString()
	if avatarURL == "" || hasSurroundingSpace(avatarURL) {
		diags.AddAttributeError(
			path.Root("avatar_url"),
			"Invalid avatar URL",
			"The avatar_url is empty or starts or ends with whitespace, which Multica removes. Remove the whitespace, or clear the picture instead of setting it empty.",
		)
	}
}

// avatarURLValue is the avatar_url to store, given the one the model holds
// (the plan, or the previous state) and the one the server returned.
func avatarURLValue(current types.String, server *string) types.String {
	// A cleared avatar comes back as "" or null; both mean unset.
	if server == nil || *server == "" {
		return types.StringNull()
	}
	// Multica gives every agent created without an avatar a random
	// "emoji:" one. While avatar_url is unset, that is the default.
	if current.IsNull() && strings.HasPrefix(*server, "emoji:") {
		return types.StringNull()
	}
	// An upload in private storage comes back as a signed URL for the same
	// stored object.
	if !current.IsNull() && client.IsServedAvatarURLFor(*server, current.ValueString()) {
		return current
	}
	return types.StringValue(*server)
}

// docFolderIDPointer is the folder ID value holds, nil for the top level:
// when it is null, unknown (left out of the configuration) or "".
func docFolderIDPointer(value types.String) *client.DocFolderID {
	if !isKnown(value) || value.ValueString() == "" {
		return nil
	}
	id := client.DocFolderID(value.ValueString())
	return &id
}

// topLevelAsEmpty is the folder_id or parent_id stored for folder: "" at the
// top level, the value that puts a doc or folder there, so a configuration
// holding "" plans no change.
func topLevelAsEmpty(folder *client.DocFolderID) string {
	if folder == nil {
		return ""
	}
	return string(*folder)
}

// idAttribute is the id attribute of a resource: the UUID that is also its
// import ID. kind names the object in the description.
func idAttribute(kind string) schema.StringAttribute {
	return schema.StringAttribute{
		Description: fmt.Sprintf("UUID of the %s. Also the import ID.", kind),
		Computed:    true,
		PlanModifiers: []planmodifier.String{
			stringplanmodifier.UseStateForUnknown(),
		},
	}
}

// checkStateWorkspace reports an error when a resource's state belongs to
// another workspace than the one the provider is configured for. Writing
// anyway would replace the data of the wrong workspace. kind names what the
// state holds, such as "the settings".
func checkStateWorkspace(c *client.Client, stateID types.String, kind string, diags *diag.Diagnostics) {
	workspaceID := client.WorkspaceID(stateID.ValueString())
	if workspaceID != c.WorkspaceID() {
		diags.AddError(
			"Resource of another workspace",
			fmt.Sprintf("The resource holds %s of workspace %q, but the provider is configured for workspace %q. Configure the provider for that workspace, or remove the resource from the state and import it with the provider's workspace ID.", kind, workspaceID, c.WorkspaceID()),
		)
	}
}

// multicaV1Requirement is what checkMulticaV1Supported demands of the server,
// for the descriptions of the attributes it checks.
var multicaV1Requirement = fmt.Sprintf("Multica %s or later. Before v0.19.2, the server must also have the `%s` feature flag on, or `%s` from v0.18.0",
	client.ProjectLeadAgentSince.Original(), client.FeatureMulticaV1, client.FeatureNewProject)

// multicaV1Setting is a configured value the server accepts only from
// client.ProjectLeadAgentSince on, and before v0.19.2 only with its
// multica_v1 or new_project flag on.
type multicaV1Setting struct {
	attribute path.Path
	// name is how a diagnostic names the setting, such as lead_agent_id.
	name string
}

// checkMulticaV1Supported rejects settings, those the configuration sets,
// on a server that is too old for them or has both multica_v1 and new_project
// off. Without it the apply would fail halfway. It asks the server only when
// there are any.
func checkMulticaV1Supported(ctx context.Context, c *client.Client, settings []multicaV1Setting, diags *diag.Diagnostics) {
	// A nil client is an unconfigured provider.
	if c == nil || len(settings) == 0 {
		return
	}
	if !c.Supports(client.ProjectLeadAgentSince) {
		for _, setting := range settings {
			diags.AddAttributeError(
				setting.attribute,
				"Attribute needs a newer Multica server",
				fmt.Sprintf("%s needs Multica %s or later, and the server runs %s. Remove the attribute or upgrade the server.",
					setting.name, client.ProjectLeadAgentSince.Original(), c.ServerVersion()),
			)
		}
		return
	}
	workspace, err := c.Workspaces.Get(ctx, c.WorkspaceID())
	if err != nil {
		diags.AddError(
			"Unable to read workspace",
			fmt.Sprintf("Reading the feature flags of workspace %q from Multica failed: %s.", c.WorkspaceID(), err),
		)
		return
	}
	// From v0.19.2 the server needs no flag and always reports new_project on.
	if workspace.FeatureFlags[client.FeatureMulticaV1] || workspace.FeatureFlags[client.FeatureNewProject] {
		return
	}
	for _, setting := range settings {
		diags.AddAttributeError(
			setting.attribute,
			"Attribute needs a Multica feature flag",
			fmt.Sprintf("%s needs a server feature flag that is off for this workspace. "+
				"Upgrade the server to Multica v0.19.2 or later, which needs no flag, "+
				"enable %s or, from v0.18.0, %s on the server (FF_MULTICA_V1=true or FF_NEW_PROJECT=true when self-hosted), "+
				"or remove the attribute.",
				setting.name, client.FeatureMulticaV1, client.FeatureNewProject),
		)
	}
}

// deletionProtectionAttribute is the deletion_protection attribute of a
// resource whose destroy loses work: kind names the object in the docs.
func deletionProtectionAttribute(kind string) schema.BoolAttribute {
	return schema.BoolAttribute{
		Description: fmt.Sprintf("While `true`, destroying the %[1]s fails, so a renamed address or a removed module cannot destroy it in one apply. Set it to `false` and apply before destroying. "+
			"Unlike `lifecycle { prevent_destroy = true }`, it is kept in state, so it still guards after the resource block is removed. "+
			"To refactor without destroying, use a `moved` block; to stop managing the %[1]s and keep it in Multica, use `removed { lifecycle { destroy = false } }`.", kind),
		Optional: true,
		Computed: true,
		Default:  booldefault.StaticBool(false),
	}
}

// checkDeletionProtection reports an error when a resource still protected
// from deletion is destroyed.
func checkDeletionProtection(protected types.Bool, kind, id string, diags *diag.Diagnostics) {
	if !protected.ValueBool() {
		return
	}
	diags.AddAttributeError(
		path.Root("deletion_protection"),
		"Deletion protection is enabled",
		fmt.Sprintf("The %s %q has deletion_protection set, so it was not destroyed. Set deletion_protection = false and apply before destroying it, or use a removed block with lifecycle { destroy = false } to stop managing it.", kind, id),
	)
}

// defaultDeletionProtectionIfNull sets a null deletion_protection to its
// default. Both an imported resource and state written before the attribute
// existed hold null, and either would otherwise show a change on the next plan.
func defaultDeletionProtectionIfNull(value *types.Bool) {
	if value.IsNull() {
		*value = types.BoolValue(false)
	}
}

// idIdentity is the identity of a resource named by the one ID Multica
// returns for it. It is the same value as the id attribute.
type idIdentity struct {
	ID types.String `tfsdk:"id"`
}

// idIdentitySchema is the identity schema of idIdentity.
func idIdentitySchema() identityschema.Schema {
	return identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"id": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "The UUID Multica returns for the object.",
			},
		},
	}
}

// importComposite imports a resource whose identity is several attributes,
// from the identity or from the import ID: the attributes' values in order,
// joined by "/". parts is the import ID split into them, ignored when there is
// no import ID.
func importComposite(ctx context.Context, parts []string, req resource.ImportStateRequest, resp *resource.ImportStateResponse, attributes ...string) {
	values := make([]types.String, len(attributes))
	if req.ID != "" {
		if len(parts) != len(attributes) || slices.Contains(parts, "") {
			resp.Diagnostics.AddError(
				"Invalid import ID",
				fmt.Sprintf("The import ID %q is not <%s>.", req.ID, strings.Join(attributes, ">/<")),
			)
			return
		}
		for i, part := range parts {
			values[i] = types.StringValue(part)
		}
	} else {
		for i, attribute := range attributes {
			resp.Diagnostics.Append(req.Identity.GetAttribute(ctx, path.Root(attribute), &values[i])...)
		}
		if resp.Diagnostics.HasError() {
			return
		}
	}
	for i, attribute := range attributes {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(attribute), values[i])...)
		resp.Diagnostics.Append(resp.Identity.SetAttribute(ctx, path.Root(attribute), values[i])...)
	}
}

// importable is a resource a list resource can fill in: one that imports by
// identity and reads the rest.
type importable interface {
	resource.ResourceWithConfigure
	resource.ResourceWithImportState
}

// listedObject is one object a lister found: the identity that names it and
// the name `terraform query` shows for it.
type listedObject struct {
	identity    any
	displayName string
}

// lister returns every object of one type in the workspace that the
// resource of that type can manage.
type lister func(ctx context.Context, c *client.Client) ([]listedObject, error)

// listResource is the list resource of a managed resource, used by
// `terraform query`. Each result is filled in the way an import is: the
// resource's ImportState with the identity, then its Read. A generated
// configuration then matches what an import followed by a plan expects.
type listResource struct {
	resource importable
	find     lister
	client   *client.Client
}

var _ list.ListResourceWithConfigure = &listResource{}

// newListResource returns the list resource of managed, finding objects
// with find.
func newListResource(managed importable, find lister) list.ListResource {
	return &listResource{resource: managed, find: find}
}

func (l *listResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	l.resource.Metadata(ctx, req, resp)
}

func (l *listResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	resp.Schema = listschema.Schema{
		Description: "Finds the workspace's objects of this resource type for `terraform query`. Each result carries the identity to import the object with " +
			"and, with `include_resource = true`, its state, from which `-generate-config-out` writes its configuration. Sensitive values are not written: set them by hand.",
	}
}

func (l *listResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	l.client = providerClient(req.ProviderData, &resp.Diagnostics)
	l.resource.Configure(ctx, req, resp)
}

func (l *listResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	objects, err := l.find(ctx, l.client)
	if err != nil {
		var diags diag.Diagnostics
		diags.AddError(
			"Unable to list objects",
			fmt.Sprintf("Listing the workspace's objects in Multica failed: %s. Check that the token can access the workspace.", err),
		)
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		var pushed int64
		for _, object := range objects {
			if req.Limit > 0 && pushed >= req.Limit {
				return
			}
			result := req.NewListResult(ctx)
			result.DisplayName = object.displayName
			result.Diagnostics.Append(result.Identity.Set(ctx, object.identity)...)
			if req.IncludeResource && !result.Diagnostics.HasError() {
				if gone := l.read(ctx, req, &result); gone {
					continue
				}
			}
			if !push(result) {
				return
			}
			pushed++
		}
	}
}

// read fills result.Resource by importing the object by its identity and
// reading it. It reports gone when Read found no object and no error,
// which happens when it is deleted between the list and the read. Errors
// are in result.Diagnostics, and the result is still pushed to show them.
func (l *listResource) read(ctx context.Context, req list.ListRequest, result *list.ListResult) (gone bool) {
	imported := resource.ImportStateResponse{
		State:    tfsdk.State{Schema: req.ResourceSchema, Raw: result.Resource.Raw},
		Identity: &tfsdk.ResourceIdentity{Schema: req.ResourceIdentitySchema, Raw: result.Identity.Raw},
	}
	l.resource.ImportState(ctx, resource.ImportStateRequest{Identity: result.Identity}, &imported)
	result.Diagnostics.Append(imported.Diagnostics...)
	if result.Diagnostics.HasError() {
		return false
	}

	read := resource.ReadResponse{
		State:    imported.State,
		Identity: &tfsdk.ResourceIdentity{Schema: req.ResourceIdentitySchema, Raw: imported.Identity.Raw},
	}
	l.resource.Read(ctx, resource.ReadRequest{State: imported.State, Identity: imported.Identity}, &read)
	result.Diagnostics.Append(read.Diagnostics...)
	if read.State.Raw.IsNull() {
		return !result.Diagnostics.HasError()
	}
	result.Resource = &tfsdk.Resource{Schema: req.ResourceSchema, Raw: read.State.Raw}
	result.Identity = read.Identity
	return false
}

// idObject is the listed object of a resource named by one ID.
func idObject(id, displayName string) listedObject {
	return listedObject{identity: idIdentity{ID: types.StringValue(id)}, displayName: displayName}
}

// writeOnlyVersionAttribute is the version attribute that goes with the
// write-only attribute name: only a change to it makes Terraform send the
// write-only value again.
func writeOnlyVersionAttribute(name string) schema.Int64Attribute {
	return schema.Int64Attribute{
		Description: fmt.Sprintf("Version of `%s`. Terraform never stores the write-only value, so it cannot see when it changes: "+
			"change this number to send the value again. Required with `%s`.", name, name),
		Optional: true,
	}
}

// validateWriteOnly checks a stored attribute and its write-only variant
// with the variant's version, all named after stored: at most one of the
// two is set, and the version is set exactly when the write-only value is.
func validateWriteOnly(stored, writeOnly attr.Value, version types.Int64, name string, diags *diag.Diagnostics) {
	writeOnlyName := name + "_wo"
	versionName := writeOnlyName + "_version"
	if !stored.IsNull() && !writeOnly.IsNull() {
		diags.AddAttributeError(
			path.Root(writeOnlyName),
			"Conflicting attributes",
			fmt.Sprintf("Set %s or %s, not both. %s keeps the value out of state.", name, writeOnlyName, writeOnlyName),
		)
	}
	if !writeOnly.IsNull() && version.IsNull() {
		diags.AddAttributeError(
			path.Root(versionName),
			"Missing attribute",
			fmt.Sprintf("%s needs %s. Change the version whenever the value changes, so the provider sends it again.", writeOnlyName, versionName),
		)
	}
	if writeOnly.IsNull() && !version.IsNull() {
		diags.AddAttributeError(
			path.Root(versionName),
			"Unused attribute",
			fmt.Sprintf("%s versions %s, which is not set. Set %s or remove %s.", versionName, writeOnlyName, writeOnlyName, versionName),
		)
	}
}

// checkStatusMapping fails when mapping, a status_mapping value, has no
// entry for a status the server would move issues off.
func checkStatusMapping(ctx context.Context, at path.Path, mapping types.Map, plan *client.StatusMappingPlan, diags *diag.Diagnostics) {
	if len(plan.Required) == 0 || mapping.IsUnknown() {
		return
	}
	targets := map[string]string{}
	if !mapping.IsNull() {
		mappingDiags := mapping.ElementsAs(ctx, &targets, false)
		diags.Append(mappingDiags...)
		if mappingDiags.HasError() {
			return
		}
	}
	for _, required := range plan.Required {
		if targets[required.StatusKey] != "" {
			continue
		}
		diags.AddAttributeError(
			at,
			"Issues would have to move",
			fmt.Sprintf("%d issue(s) are on the status %q, which the change leaves out. The provider never moves issues on its own: "+
				"name the status to move them to in %s, for example { %s = \"todo\" }, or move the issues in Multica first.",
				required.IssueCount, required.StatusKey, at, required.StatusKey),
		)
	}
}

// nonEmptyPointer returns a pointer to value's string, or nil when value is
// null, unknown or "".
func nonEmptyPointer(value types.String) *string {
	if !isKnown(value) || value.ValueString() == "" {
		return nil
	}
	return value.ValueStringPointer()
}

// int32Pointer returns value as a request field: nil when it is unset.
func int32Pointer(value types.Int64) *int32 {
	if !isKnown(value) {
		return nil
	}
	v := int32(value.ValueInt64())
	return &v
}

// nonEmptyString returns value as an attribute: null when the server has
// none or an empty one, which is what an update sends to clear it.
func nonEmptyString(value *string) types.String {
	if value == nil || *value == "" {
		return types.StringNull()
	}
	return types.StringValue(*value)
}

// stringOrEmpty returns *value, or "" when value is nil.
func stringOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// checkJSONObject reports an error on attribute when value is set and not a
// JSON object. The message does not quote the value, so it is safe on a
// sensitive attribute.
func checkJSONObject(value types.String, attribute string, diags *diag.Diagnostics) {
	if !isKnown(value) {
		return
	}
	var object map[string]json.RawMessage
	if json.Unmarshal([]byte(value.ValueString()), &object) != nil || object == nil {
		diags.AddAttributeError(
			path.Root(attribute),
			"Invalid "+attribute,
			fmt.Sprintf("%s is not a JSON object. Write it with jsonencode of an object, for example jsonencode({}).", attribute),
		)
	}
}
