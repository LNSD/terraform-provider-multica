// Package datasources implements the Multica Terraform data sources, one
// file per data source.
package datasources

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// guestsNote is added to both data sources' descriptions.
const guestsNote = "Guests are not returned: the server only lists them to clients that declare they can show them, and the provider does not."

// providerClient returns the client the provider passed to a data source's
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
			fmt.Sprintf("The data source expected a *client.Client and got %T. This is a bug in the provider; please report it.", providerData),
		)
		return nil
	}
	return multicaClient
}

// requireNonEmptyFilter reports an attribute error when a filter is set to
// "". Leaving the filter out is how a configuration asks for no filtering,
// so an empty value (often an unset variable) is a mistake that would
// otherwise silently match everything.
func requireNonEmptyFilter(value types.String, attribute string, diagnostics *diag.Diagnostics) {
	if value.IsNull() || value.IsUnknown() || value.ValueString() != "" {
		return
	}
	diagnostics.AddAttributeError(
		path.Root(attribute),
		"Empty "+attribute,
		"The "+attribute+" filter is set to an empty string. Set it to a value, or leave it out to match everything.",
	)
}

func newMemberModel(member client.Member) memberModel {
	return memberModel{
		ID:     types.StringValue(string(member.ID)),
		UserID: types.StringValue(string(member.UserID)),
		Email:  types.StringValue(member.Email),
		Name:   types.StringValue(member.Name),
		Role:   types.StringValue(member.Role),
	}
}

// memberAttributes is the schema of memberModel with every attribute
// computed: the elements of multica_members.members, and the base of
// multica_member.
func memberAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":      schema.StringAttribute{Description: "UUID of the membership in the workspace.", Computed: true},
		"user_id": schema.StringAttribute{Description: "UUID of the user. Pass it where a member is expected, for example `multica_project.lead_id`.", Computed: true},
		"email":   schema.StringAttribute{Description: "Email address of the member.", Computed: true},
		"name":    schema.StringAttribute{Description: "Display name of the member.", Computed: true},
		"role":    schema.StringAttribute{Description: "`owner`, `admin` or `member`.", Computed: true},
	}
}

// runtimeAttributes is the schema of runtimeModel with every attribute
// computed: the elements of multica_runtimes.runtimes, and the base of
// multica_runtime.
func runtimeAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":               schema.StringAttribute{Description: "UUID of the runtime. Pass it to `multica_agent.runtime_id`.", Computed: true},
		"name":             schema.StringAttribute{Description: "Name of the runtime as Multica shows it.", Computed: true},
		"runtime_provider": schema.StringAttribute{Description: "Agent CLI behind the runtime, for example `claude` or `codex`.", Computed: true},
		"runtime_mode":     schema.StringAttribute{Description: "`local` or `cloud`.", Computed: true},
		"status":           schema.StringAttribute{Description: "`online` or `offline`, when the data source was read.", Computed: true},
		"owner_id":         schema.StringAttribute{Description: "UUID of the member who owns the runtime.", Computed: true},
		"visibility":       schema.StringAttribute{Description: "`private` (owner and members it is shared with) or `public` (every workspace member).", Computed: true},
		"daemon_id":        schema.StringAttribute{Description: "ID of the machine whose daemon registered the runtime. Pass it to `multica_runtime_profile.daemon_id`. Null for a cloud runtime.", Computed: true},
	}
}

func newRuntimeModel(runtime client.Runtime) runtimeModel {
	ownerID := ""
	if runtime.OwnerID != nil {
		ownerID = string(*runtime.OwnerID)
	}
	daemonID := types.StringNull()
	if runtime.DaemonID != nil {
		daemonID = types.StringValue(string(*runtime.DaemonID))
	}
	return runtimeModel{
		ID:              types.StringValue(string(runtime.ID)),
		Name:            types.StringValue(runtime.DisplayName()),
		RuntimeProvider: types.StringValue(runtime.Provider),
		RuntimeMode:     types.StringValue(runtime.RuntimeMode),
		Status:          types.StringValue(runtime.Status),
		OwnerID:         types.StringValue(ownerID),
		Visibility:      types.StringValue(runtime.Visibility),
		DaemonID:        daemonID,
	}
}
