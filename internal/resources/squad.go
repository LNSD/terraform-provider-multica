package resources

import (
	"context"
	"fmt"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// The values the server accepts for a squad's handoff mode and a member's
// type. Upstream: IsValidSquadHandoffMode in server/internal/service and
// AddSquadMember in server/internal/handler/squad.go.
var (
	squadHandoffModes = []string{string(client.SquadHandoffLeader), string(client.SquadHandoffDirect)}
	squadMemberTypes  = []string{string(client.SquadMemberAgent), string(client.SquadMemberHuman)}
)

var (
	_ resource.ResourceWithConfigure      = &squadResource{}
	_ resource.ResourceWithImportState    = &squadResource{}
	_ resource.ResourceWithIdentity       = &squadResource{}
	_ resource.ResourceWithValidateConfig = &squadResource{}
	_ resource.ResourceWithModifyPlan     = &squadResource{}
)

// NewSquadResource returns the multica_squad resource.
func NewSquadResource() resource.Resource {
	return &squadResource{}
}

// NewSquadListResource returns the multica_squad list resource, which finds the
// workspace's objects for `terraform query`.
func NewSquadListResource() list.ListResource {
	return newListResource(&squadResource{}, listSquads)
}

// squadResource manages one Multica squad and its members.
type squadResource struct {
	client *client.Client
}

// squadModel maps the multica_squad schema.
type squadModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	Description  types.String `tfsdk:"description"`
	Instructions types.String `tfsdk:"instructions"`
	HandoffMode  types.String `tfsdk:"handoff_mode"`
	LeaderID     types.String `tfsdk:"leader_id"`
	AvatarURL    types.String `tfsdk:"avatar_url"`
	// Members is a set of squadMemberModel. It never holds the leader.
	Members            types.Set  `tfsdk:"members"`
	DeletionProtection types.Bool `tfsdk:"deletion_protection"`
}

// squadMemberModel maps one element of the members set.
type squadMemberModel struct {
	Type types.String `tfsdk:"type"`
	ID   types.String `tfsdk:"id"`
	Role types.String `tfsdk:"role"`
}

// squadMemberAttrTypes is the object type of a members element.
var squadMemberAttrTypes = map[string]attr.Type{
	"type": types.StringType,
	"id":   types.StringType,
	"role": types.StringType,
}

func (r *squadResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_squad"
}

func (r *squadResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A squad of agents and members in the Multica workspace, led by an agent. " +
			"Destroying the resource archives the squad; its issues and autopilots, and the workflow steps that hand off to it, pass to the leader.",
		Attributes: map[string]schema.Attribute{
			"deletion_protection": deletionProtectionAttribute("squad"),
			"id": schema.StringAttribute{
				Description: "UUID of the squad. Also the import ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Name of the squad.",
				Required:    true,
			},
			"description": schema.StringAttribute{
				Description: "Free-text description." +
					" Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"instructions": schema.StringAttribute{
				Description: "Instructions given to the squad's agents." +
					" Left unset, Terraform does not manage them, so a change made in Multica is kept; `\"\"` clears them.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"handoff_mode": schema.StringAttribute{
				Description: fmt.Sprintf("How members pass an issue to each other: `leader` (through the leader) or `direct`. "+
					"A new squad hands off through the leader. "+
					"Left unset, Terraform does not manage it, so a mode picked in Multica is kept. "+
					"Requires Multica %s or later.", client.SquadHandoffModeSince.Original()),
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"leader_id": schema.StringAttribute{
				Description: "UUID of the agent leading the squad. The leader is always a member and is not listed in `members`. " +
					"Changing it to an agent without a runtime pauses the squad's autopilots. " +
					"With `members` unset, a previous leader stays a member and then appears in `members`.",
				Required: true,
			},
			"avatar_url": schema.StringAttribute{
				Description: "URL of the squad's picture, for example the `url` of a `multica_file`. " +
					"Left unset, Terraform does not manage the avatar, so a picture uploaded in Multica is kept; " +
					"removing a configured URL leaves the avatar as it is. " +
					"Sensitive because a URL to a private upload carries its download signature.",
				Optional:  true,
				Sensitive: true,
			},
			"members": schema.SetNestedAttribute{
				Description: "Authoritative. Every member of the squad except the leader. Set, it is the whole set: a member added elsewhere shows as drift. " +
					"Do not combine with `multica_squad_member` on the same squad. " +
					"Left unset, the members on the server are not managed; `[]` removes every member except the leader.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"type": schema.StringAttribute{
							Description: "What `id` names: `agent` or `member` (a person in the workspace).",
							Required:    true,
						},
						"id": schema.StringAttribute{
							Description: "UUID of the agent or workspace member.",
							Required:    true,
						},
						"role": schema.StringAttribute{
							Description: "Free text describing the member's part in the squad. " +
								"Managed with the rest of `members`: unset, it is `\"\"`, so the next apply clears a role written in Multica.",
							Optional: true,
							Computed: true,
							Default:  stringdefault.StaticString(""),
						},
					},
				},
			},
		},
	}
}

func (r *squadResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *squadResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *squadResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config squadModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if isKnown(config.HandoffMode) && !slices.Contains(squadHandoffModes, config.HandoffMode.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("handoff_mode"),
			"Invalid squad handoff mode",
			fmt.Sprintf("The handoff mode %q is not supported. Use one of %q.", config.HandoffMode.ValueString(), squadHandoffModes),
		)
	}

	resp.Diagnostics.Append(validateAvatarURL(config.AvatarURL)...)

	if !isKnown(config.Members) {
		return
	}
	var members []squadMemberModel
	resp.Diagnostics.Append(config.Members.ElementsAs(ctx, &members, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	for _, member := range members {
		if isKnown(member.Type) && !slices.Contains(squadMemberTypes, member.Type.ValueString()) {
			resp.Diagnostics.AddAttributeError(
				path.Root("members"),
				"Invalid squad member type",
				fmt.Sprintf("The member type %q is not supported. Use one of %q.", member.Type.ValueString(), squadMemberTypes),
			)
		}
		// The server lists the leader as a member, but members leaves it out
		// so that leader_id alone says who leads.
		isLeader := member.Type.ValueString() == string(client.SquadMemberAgent) &&
			isKnown(config.LeaderID) && member.ID.ValueString() == config.LeaderID.ValueString()
		if isLeader {
			resp.Diagnostics.AddAttributeError(
				path.Root("members"),
				"Squad leader listed as a member",
				"The leader is always a member of its squad. Set it in leader_id only, not in members.",
			)
		}
	}
}

// ModifyPlan rejects a handoff_mode the server is too old for, and plans
// members as unknown when the leader changes while they are unset.
func (r *squadResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// A null plan is a destroy.
	if req.Plan.Raw.IsNull() {
		return
	}
	r.checkHandoffModeSupported(ctx, req, resp)
	planMembersOnLeaderChange(ctx, req, resp)
}

// checkHandoffModeSupported rejects a handoff_mode the server is too old
// for. Unset, it is not sent, and an older server hands off through the
// leader anyway.
func (r *squadResource) checkHandoffModeSupported(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// A nil client is an unconfigured provider.
	if r.client == nil || r.client.Supports(client.SquadHandoffModeSince) {
		return
	}
	var handoffMode types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("handoff_mode"), &handoffMode)...)
	if handoffMode.IsNull() {
		return
	}
	resp.Diagnostics.AddAttributeError(
		path.Root("handoff_mode"),
		"Attribute needs a newer Multica server",
		fmt.Sprintf("handoff_mode needs Multica %s or later, and the server runs %s. Remove the attribute or upgrade the server.",
			client.SquadHandoffModeSince.Original(), r.client.ServerVersion()),
	)
}

// planMembersOnLeaderChange plans members as unknown when they are unset and
// the leader changes: the server keeps the previous leader as a member and
// the new one leaves members, so the value from the state would not survive
// the apply.
func planMembersOnLeaderChange(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() {
		return
	}
	var config, plan, state squadModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !config.Members.IsNull() || plan.LeaderID.Equal(state.LeaderID) {
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("members"),
		types.SetUnknown(types.ObjectType{AttrTypes: squadMemberAttrTypes}))...)
}

func (r *squadResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config squadModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request := client.CreateSquadRequest{
		Name:        plan.Name.ValueString(),
		Description: config.Description.ValueString(),
		LeaderID:    client.AgentID(plan.LeaderID.ValueString()),
		AvatarURL:   plan.AvatarURL.ValueStringPointer(),
	}
	squad, err := r.client.Squads.Create(ctx, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create squad",
			fmt.Sprintf("Creating squad %q in Multica failed: %s.", plan.Name.ValueString(), err),
		)
		return
	}
	// The squad exists from here on: state records it, with no members
	// but its leader, before the calls that can still fail, so a failure
	// leaves a tainted resource.
	// written is what the server holds; plan keeps the members to add.
	applySquad(&plan, squad)
	written := plan
	written.Members = types.SetValueMust(types.ObjectType{AttrTypes: squadMemberAttrTypes}, []attr.Value{})
	resp.Diagnostics.Append(resp.State.Set(ctx, &written)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The create request cannot carry instructions or the handoff mode.
	if !config.Instructions.IsNull() || !config.HandoffMode.IsNull() {
		request := client.UpdateSquadRequest{
			Instructions: config.Instructions.ValueStringPointer(),
			HandoffMode:  handoffModePointer(config.HandoffMode),
		}
		squad, err = r.client.Squads.Update(ctx, squad.ID, request)
		if err != nil {
			resp.Diagnostics.AddError(
				"Unable to configure squad",
				fmt.Sprintf("Setting the instructions and handoff mode of squad %q in Multica failed: %s.", plan.ID.ValueString(), err),
			)
			return
		}
		applySquad(&plan, squad)
		applySquad(&written, squad)
		resp.Diagnostics.Append(resp.State.Set(ctx, &written)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	// Members are added one by one.
	if !config.Members.IsNull() {
		resp.Diagnostics.Append(r.syncMembers(ctx, squad.ID, plan)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	members, diags := r.readMembers(ctx, squad)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.Members = members
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *squadResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state squadModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	defaultDeletionProtectionIfNull(&state.DeletionProtection)

	id := client.SquadID(state.ID.ValueString())
	squad, err := r.client.Squads.Get(ctx, id)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read squad",
			fmt.Sprintf("Reading squad %q from Multica failed: %s. Check that the token can access the workspace.", id, err),
		)
		return
	}
	// Deleting a squad archives it. An archived squad is gone as far as
	// Terraform is concerned.
	if squad.ArchivedAt != nil {
		resp.State.RemoveResource(ctx)
		return
	}

	applySquad(&state, squad)
	members, diags := r.readMembers(ctx, squad)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.Members = members
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *squadResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config squadModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The name is always sent; an optional attribute only when the
	// configuration sets it, so the server keeps a value set in Multica.
	name := plan.Name.ValueString()
	request := client.UpdateSquadRequest{
		Name:         &name,
		Description:  config.Description.ValueStringPointer(),
		Instructions: config.Instructions.ValueStringPointer(),
		HandoffMode:  handoffModePointer(config.HandoffMode),
		AvatarURL:    plan.AvatarURL.ValueStringPointer(),
	}
	// A new leader is sent only when it changes: the server adds it as a
	// member, and the previous leader stays one unless syncMembers removes it.
	if !plan.LeaderID.Equal(state.LeaderID) {
		leaderID := client.AgentID(plan.LeaderID.ValueString())
		request.LeaderID = &leaderID
	}

	id := client.SquadID(state.ID.ValueString())
	squad, err := r.client.Squads.Update(ctx, id, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to update squad",
			fmt.Sprintf("Updating squad %q in Multica failed: %s.", id, err),
		)
		return
	}

	// Left unset, the members are not managed and never written.
	if !config.Members.IsNull() {
		resp.Diagnostics.Append(r.syncMembers(ctx, id, plan)...)
		if resp.Diagnostics.HasError() {
			// The squad update landed: state records it, with the
			// members of the prior state.
			written := plan
			applySquad(&written, squad)
			written.Members = state.Members
			resp.Diagnostics.Append(resp.State.Set(ctx, &written)...)
			resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: written.ID})...)
			return
		}
	}

	applySquad(&plan, squad)
	members, diags := r.readMembers(ctx, squad)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		// The update landed: state records it, with the members of the
		// prior state.
		members = state.Members
	}
	plan.Members = members
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *squadResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state squadModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	checkDeletionProtection(state.DeletionProtection, "squad", state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.SquadID(state.ID.ValueString())
	err := r.client.Squads.Delete(ctx, id)
	// A squad already gone is what Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to delete squad",
			fmt.Sprintf("Archiving squad %q in Multica failed: %s. Check that the token may manage the squad.", id, err),
		)
	}
}

func (r *squadResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// handoffModePointer is the handoff mode value holds, nil when it is null.
func handoffModePointer(value types.String) *client.SquadHandoffMode {
	if value.IsNull() {
		return nil
	}
	handoffMode := client.SquadHandoffMode(value.ValueString())
	return &handoffMode
}

// squadMemberKey identifies a member within a squad. A member's role is not
// part of its identity.
type squadMemberKey struct {
	memberType client.SquadMemberType
	id         string
}

// syncMembers makes the squad's members, other than the leader, exactly the
// planned members: it removes the others, adds the missing ones and sets
// each role. The members endpoints take one member per call, so there is no
// single request that replaces them.
func (r *squadResource) syncMembers(ctx context.Context, id client.SquadID, plan squadModel) diag.Diagnostics {
	var diags diag.Diagnostics

	var plannedMembers []squadMemberModel
	diags.Append(plan.Members.ElementsAs(ctx, &plannedMembers, false)...)
	if diags.HasError() {
		return diags
	}
	planned := map[squadMemberKey]string{}
	for _, member := range plannedMembers {
		key := squadMemberKey{memberType: client.SquadMemberType(member.Type.ValueString()), id: member.ID.ValueString()}
		planned[key] = member.Role.ValueString()
	}

	serverMembers, err := r.client.Squads.ListMembers(ctx, id)
	if err != nil {
		diags.AddError("Unable to read squad members", fmt.Sprintf("Listing the members of squad %q failed: %s.", id, err))
		return diags
	}
	leaderID := plan.LeaderID.ValueString()
	current := map[squadMemberKey]string{}
	for _, member := range nonLeaderMembers(serverMembers, leaderID) {
		current[squadMemberKey{memberType: member.MemberType, id: member.MemberID}] = member.Role
	}

	for key := range current {
		if _, keep := planned[key]; keep {
			continue
		}
		if err := r.client.Squads.RemoveMember(ctx, id, key.memberType, key.id); err != nil {
			diags.AddError("Unable to remove squad member", err.Error()+".")
			return diags
		}
	}
	for key, role := range planned {
		member := client.SquadMember{MemberType: key.memberType, MemberID: key.id, Role: role}
		currentRole, exists := current[key]
		if !exists {
			err = r.client.Squads.AddMember(ctx, id, member)
		} else if currentRole != role {
			err = r.client.Squads.UpdateMemberRole(ctx, id, member)
		}
		if err != nil {
			diags.AddError("Unable to set squad member", err.Error()+".")
			return diags
		}
	}
	return diags
}

// applySquad copies what the server returned for the squad into model.
func applySquad(model *squadModel, squad *client.Squad) {
	model.ID = types.StringValue(string(squad.ID))
	model.Name = types.StringValue(squad.Name)
	model.Description = types.StringValue(squad.Description)
	model.Instructions = types.StringValue(squad.Instructions)
	model.LeaderID = types.StringValue(string(squad.LeaderID))
	// Left unset, the avatar is not managed: the server's stays out of
	// state, and Update sends nothing.
	if !model.AvatarURL.IsNull() {
		model.AvatarURL = avatarURLValue(model.AvatarURL, squad.AvatarURL)
	}
	// A server older than Multica 0.13 has no handoff mode and always hands
	// off through the leader.
	handoffMode := squad.HandoffMode
	if handoffMode == "" {
		handoffMode = client.SquadHandoffLeader
	}
	model.HandoffMode = types.StringValue(string(handoffMode))
}

// readMembers returns the members the server holds for squad, without its
// leader. Member changes do not alter the squad itself, so a squad returned
// before syncMembers is still current.
func (r *squadResource) readMembers(ctx context.Context, squad *client.Squad) (types.Set, diag.Diagnostics) {
	var diags diag.Diagnostics
	memberType := types.ObjectType{AttrTypes: squadMemberAttrTypes}

	serverMembers, err := r.client.Squads.ListMembers(ctx, squad.ID)
	if err != nil {
		diags.AddError("Unable to read squad members", fmt.Sprintf("Listing the members of squad %q failed: %s.", squad.ID, err))
		return types.SetNull(memberType), diags
	}

	// An empty slice, not nil: a nil slice would make a null set, and state
	// holds the server's members even when the configuration leaves them unset.
	members := []squadMemberModel{}
	for _, member := range nonLeaderMembers(serverMembers, string(squad.LeaderID)) {
		members = append(members, squadMemberModel{
			Type: types.StringValue(string(member.MemberType)),
			ID:   types.StringValue(member.MemberID),
			Role: types.StringValue(member.Role),
		})
	}
	memberSet, setDiags := types.SetValueFrom(ctx, memberType, members)
	diags.Append(setDiags...)
	return memberSet, diags
}

// nonLeaderMembers returns members without the leader agent.
func nonLeaderMembers(members []client.SquadMember, leaderID string) []client.SquadMember {
	var others []client.SquadMember
	for _, member := range members {
		if member.MemberType == client.SquadMemberAgent && member.MemberID == leaderID {
			continue
		}
		others = append(others, member)
	}
	return others
}

// listSquads is the lister of multica_squad.
func listSquads(ctx context.Context, c *client.Client) ([]listedObject, error) {
	squads, err := c.Squads.List(ctx)
	if err != nil {
		return nil, err
	}
	objects := make([]listedObject, 0, len(squads))
	for _, squad := range squads {
		if squad.ArchivedAt == nil {
			objects = append(objects, idObject(string(squad.ID), squad.Name))
		}
	}
	return objects, nil
}
