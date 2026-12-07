package resources

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// Who may invoke an agent is held in three attributes: permission_mode and
// invocation_targets, and the deprecated visibility, which can only say
// "owner only" or "the whole workspace". A configuration sets either
// visibility or the other two, never both.
//
// An agent whose configuration sets none of the three keeps whatever the
// server has: the provider then never sends a permission, so an allow-list
// set in the UI survives an unrelated update.

// Values of the visibility attribute.
const (
	// visibilityPrivate: only the agent's owner may invoke it.
	visibilityPrivate = "private"
	// visibilityWorkspace: every member of the workspace may invoke it.
	visibilityWorkspace = "workspace"
)

// Values of the permission_mode attribute.
const (
	permissionModePrivate  = string(client.PermissionModePrivate)
	permissionModePublicTo = string(client.PermissionModePublicTo)
)

// Values of the type attribute of an invocation target.
const (
	targetTypeWorkspace = string(client.InvocationTargetWorkspace)
	targetTypeMember    = string(client.InvocationTargetMember)
	targetTypeTeam      = string(client.InvocationTargetTeam)
)

// invocationTargetModel maps one invocation_targets element.
type invocationTargetModel struct {
	Type types.String `tfsdk:"type"`
	// ID is null for a workspace target.
	ID types.String `tfsdk:"id"`
}

// invocationTargetType is the object type of one invocation_targets element.
var invocationTargetType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"type": types.StringType,
	"id":   types.StringType,
}}

// configuresPermission reports whether the configuration says who may invoke
// the agent. Only then does the provider send a permission.
func configuresPermission(config agentModel) bool {
	return !config.Visibility.IsNull() || !config.PermissionMode.IsNull() || !config.InvocationTargets.IsNull()
}

// validatePermissionConfig rejects a permission the server would refuse or
// silently change.
func validatePermissionConfig(ctx context.Context, config agentModel, diags *diag.Diagnostics) {
	if isKnown(config.Visibility) {
		visibility := config.Visibility.ValueString()
		if visibility != visibilityPrivate && visibility != visibilityWorkspace {
			diags.AddAttributeError(
				path.Root("visibility"),
				"Invalid visibility",
				fmt.Sprintf("The visibility %q is not supported. Use %q or %q.", visibility, visibilityPrivate, visibilityWorkspace),
			)
		}
	}

	if !config.Visibility.IsNull() && (!config.PermissionMode.IsNull() || !config.InvocationTargets.IsNull()) {
		diags.AddAttributeError(
			path.Root("visibility"),
			"Conflicting permission attributes",
			"The visibility attribute cannot be set together with permission_mode or invocation_targets. Remove visibility: it is deprecated.",
		)
		return
	}

	if isKnown(config.PermissionMode) {
		mode := config.PermissionMode.ValueString()
		switch {
		case mode != permissionModePrivate && mode != permissionModePublicTo:
			diags.AddAttributeError(
				path.Root("permission_mode"),
				"Invalid permission mode",
				fmt.Sprintf("The permission_mode %q is not supported. Use %q or %q.", mode, permissionModePrivate, permissionModePublicTo),
			)
		case mode == permissionModePrivate && !config.InvocationTargets.IsNull():
			// The server ignores the targets of a private agent.
			diags.AddAttributeError(
				path.Root("invocation_targets"),
				"Invocation targets on a private agent",
				"Only the owner may invoke a private agent, so invocation_targets cannot be set with permission_mode \"private\". Remove invocation_targets, or use permission_mode \"public_to\".",
			)
		case mode == permissionModePublicTo && config.InvocationTargets.IsNull():
			diags.AddAttributeError(
				path.Root("invocation_targets"),
				"Missing invocation targets",
				"permission_mode \"public_to\" needs invocation_targets naming who may invoke the agent.",
			)
		}
	}

	if !isKnown(config.InvocationTargets) {
		return
	}
	if len(config.InvocationTargets.Elements()) == 0 {
		diags.AddAttributeError(
			path.Root("invocation_targets"),
			"Empty invocation targets",
			"invocation_targets needs at least one target. To let only the owner invoke the agent, use permission_mode \"private\" instead.",
		)
		return
	}
	var targets []invocationTargetModel
	diags.Append(config.InvocationTargets.ElementsAs(ctx, &targets, true)...)
	for _, target := range targets {
		validateInvocationTarget(target, diags)
	}
}

// validateInvocationTarget checks that a target's id matches its type.
func validateInvocationTarget(target invocationTargetModel, diags *diag.Diagnostics) {
	if !isKnown(target.Type) {
		return
	}
	targetType := target.Type.ValueString()
	switch targetType {
	case targetTypeWorkspace:
		if !target.ID.IsNull() {
			diags.AddAttributeError(
				path.Root("invocation_targets"),
				"Invalid invocation target",
				"A \"workspace\" target covers every member and has no id. Remove the id.",
			)
		}
	case targetTypeMember, targetTypeTeam:
		if target.ID.IsNull() {
			diags.AddAttributeError(
				path.Root("invocation_targets"),
				"Invalid invocation target",
				fmt.Sprintf("A %q target needs the id of the %s.", targetType, targetType),
			)
			return
		}
		if isKnown(target.ID) && !uuidPattern.MatchString(target.ID.ValueString()) {
			diags.AddAttributeError(
				path.Root("invocation_targets"),
				"Invalid invocation target",
				fmt.Sprintf("The %s id %q is not a lower-case UUID.", targetType, target.ID.ValueString()),
			)
		}
	default:
		diags.AddAttributeError(
			path.Root("invocation_targets"),
			"Invalid invocation target",
			fmt.Sprintf("The target type %q is not supported. Use %q, %q or %q.", targetType, targetTypeWorkspace, targetTypeMember, targetTypeTeam),
		)
	}
}

// planPermission fills in the permission attributes the configuration does
// not set but implies, so the plan shows what the apply will send.
//
// With visibility set, permission_mode and invocation_targets are planned
// from it. This is what makes a change visible when the server holds an
// allow-list that visibility cannot express: that allow-list reads back as
// visibility "private", so visibility alone would show no diff.
//
// With permission_mode or invocation_targets set, visibility is planned as
// the server will derive it.
//
// With none set, the prior state is kept by UseStateForUnknown.
func planPermission(config agentModel, plan *agentModel) diag.Diagnostics {
	var diags diag.Diagnostics
	if !config.Visibility.IsNull() {
		if !isKnown(config.Visibility) {
			plan.PermissionMode = types.StringUnknown()
			plan.InvocationTargets = types.SetUnknown(invocationTargetType)
			return diags
		}
		plan.PermissionMode = types.StringValue(permissionModePrivate)
		var targets []client.InvocationTarget
		if config.Visibility.ValueString() == visibilityWorkspace {
			plan.PermissionMode = types.StringValue(permissionModePublicTo)
			targets = append(targets, client.WorkspaceTarget())
		}
		plan.InvocationTargets, diags = invocationTargetsValue(targets)
		return diags
	}

	if config.PermissionMode.IsNull() && config.InvocationTargets.IsNull() {
		return diags
	}

	// While the mode, or targets without a mode, are unknown, the
	// configuration may still resolve to any permission, or to none.
	if config.PermissionMode.IsUnknown() || (config.PermissionMode.IsNull() && config.InvocationTargets.IsUnknown()) {
		plan.PermissionMode = types.StringUnknown()
		// Configured targets stay as configured; only computed ones, which
		// could otherwise carry a stale set from the state, become unknown.
		if config.InvocationTargets.IsNull() {
			plan.InvocationTargets = types.SetUnknown(invocationTargetType)
		}
		plan.Visibility = types.StringUnknown()
		return diags
	}

	// Targets without a mode can only mean "public_to".
	if config.PermissionMode.IsNull() {
		plan.PermissionMode = types.StringValue(permissionModePublicTo)
	}
	if plan.PermissionMode.ValueString() == permissionModePrivate {
		plan.InvocationTargets, diags = invocationTargetsValue(nil)
	}
	plan.Visibility = visibilityFor(plan.PermissionMode, plan.InvocationTargets)

	// ValidateConfig sees only the configuration. ignore_changes can still
	// plan "public_to" with the prior, empty allow-list.
	if plan.PermissionMode.ValueString() == permissionModePublicTo && !plan.InvocationTargets.IsUnknown() && len(plan.InvocationTargets.Elements()) == 0 {
		diags.AddAttributeError(
			path.Root("invocation_targets"),
			"Empty invocation targets",
			"The plan gives a \"public_to\" agent no invocation_targets, for example because ignore_changes keeps an empty allow-list. Set invocation_targets, or use permission_mode \"private\".",
		)
	}
	return diags
}

// visibilityFor derives the legacy visibility from permission_mode and
// invocation_targets, the way the server derives its visibility field: an
// agent the whole workspace may invoke is "workspace", any other is
// "private". Planning and reading both use it, so they always agree.
//
// An allow-list of single members or teams therefore reads as "private".
func visibilityFor(mode types.String, targets types.Set) types.String {
	if !isKnown(mode) || targets.IsUnknown() {
		return types.StringUnknown()
	}
	if mode.ValueString() != permissionModePublicTo {
		return types.StringValue(visibilityPrivate)
	}
	for _, element := range targets.Elements() {
		target, ok := element.(types.Object)
		if !ok {
			continue
		}
		targetType, ok := target.Attributes()["type"].(types.String)
		if !ok || targetType.IsUnknown() {
			return types.StringUnknown()
		}
		if targetType.ValueString() == targetTypeWorkspace {
			return types.StringValue(visibilityWorkspace)
		}
	}
	return types.StringValue(visibilityPrivate)
}

// plannedPermission builds the permission to send from the planned
// permission_mode and invocation_targets. Call it only when
// configuresPermission holds; planPermission has then made both known.
func plannedPermission(ctx context.Context, plan agentModel) (client.Permission, diag.Diagnostics) {
	if plan.PermissionMode.ValueString() == permissionModePrivate {
		return client.PrivatePermission(), nil
	}

	var models []invocationTargetModel
	diags := plan.InvocationTargets.ElementsAs(ctx, &models, false)
	if diags.HasError() {
		return client.Permission{}, diags
	}
	var targets []client.InvocationTarget
	for _, model := range models {
		id := model.ID.ValueString()
		switch model.Type.ValueString() {
		case targetTypeWorkspace:
			targets = append(targets, client.WorkspaceTarget())
		case targetTypeMember:
			targets = append(targets, client.MemberTarget(client.MemberID(id)))
		case targetTypeTeam:
			targets = append(targets, client.TeamTarget(client.TeamID(id)))
		}
	}
	// ValidateConfig and ModifyPlan reject an empty allow-list; this guard
	// keeps a missed case an error rather than a crash.
	if len(targets) == 0 {
		diags.AddAttributeError(
			path.Root("invocation_targets"),
			"Empty invocation targets",
			"A \"public_to\" agent needs at least one invocation target.",
		)
		return client.Permission{}, diags
	}
	return client.PublicPermission(targets[0], targets[1:]...), diags
}

// invocationTargetsValue is the invocation_targets attribute for the
// allow-list the server returned.
func invocationTargetsValue(targets []client.InvocationTarget) (types.Set, diag.Diagnostics) {
	var diags diag.Diagnostics
	// No allow-list is null, not an empty set: an empty set is not valid
	// configuration, so `terraform query` would generate a config that fails.
	if len(targets) == 0 {
		return types.SetNull(invocationTargetType), diags
	}
	var elements []attr.Value
	for _, target := range targets {
		// The server stores a workspace target with the workspace's ID and
		// returns it, but the attribute has no id for a workspace target.
		id := types.StringNull()
		if target.ID() != "" && target.Type() != client.InvocationTargetWorkspace {
			id = types.StringValue(target.ID())
		}
		element, objectDiags := types.ObjectValue(invocationTargetType.AttrTypes, map[string]attr.Value{
			"type": types.StringValue(string(target.Type())),
			"id":   id,
		})
		diags.Append(objectDiags...)
		elements = append(elements, element)
	}
	if diags.HasError() {
		return types.SetUnknown(invocationTargetType), diags
	}
	value, setDiags := types.SetValue(invocationTargetType, elements)
	diags.Append(setDiags...)
	return value, diags
}

// checkPermissionApplied reports an error when the server did not store the
// permission the provider sent. Multica ignores a permission change from
// anyone but the agent's owner, without an error.
func checkPermissionApplied(plan, result agentModel, id client.AgentID, diags *diag.Diagnostics) {
	if plan.PermissionMode.Equal(result.PermissionMode) && plan.InvocationTargets.Equal(result.InvocationTargets) {
		return
	}
	diags.AddError(
		"Agent permission not changed",
		fmt.Sprintf("Multica did not change who may invoke agent %q. Only the agent's owner may change who can invoke it, and the server ignores the change from anyone else. "+
			"Apply as the owner, or remove permission_mode, invocation_targets and visibility from the configuration to leave the permission as it is.", id),
	)
}
