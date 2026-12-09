package resources

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var (
	_ resource.ResourceWithConfigure      = &squadMemberResource{}
	_ resource.ResourceWithImportState    = &squadMemberResource{}
	_ resource.ResourceWithIdentity       = &squadMemberResource{}
	_ resource.ResourceWithValidateConfig = &squadMemberResource{}
	_ resource.ResourceWithModifyPlan     = &squadMemberResource{}
)

// NewSquadMemberResource returns the multica_squad_member resource.
func NewSquadMemberResource() resource.Resource {
	return &squadMemberResource{}
}

// NewSquadMemberListResource returns the multica_squad_member list resource,
// which finds the workspace's objects for `terraform query`.
func NewSquadMemberListResource() list.ListResource {
	return newListResource(&squadMemberResource{}, listSquadMembers)
}

// squadMemberResource manages one non-leader member of one squad. The
// members endpoints take one member per call, so each membership is a
// resource of its own (docs/code/tf-apply-safety.md §1).
type squadMemberResource struct {
	client *client.Client
}

// squadMemberResourceModel maps the multica_squad_member schema.
type squadMemberResourceModel struct {
	SquadID    types.String `tfsdk:"squad_id"`
	MemberType types.String `tfsdk:"member_type"`
	MemberID   types.String `tfsdk:"member_id"`
	Role       types.String `tfsdk:"role"`
}

// squadMemberIdentity is the identity of a membership: the squad and the
// agent or workspace member in it.
type squadMemberIdentity struct {
	SquadID    types.String `tfsdk:"squad_id"`
	MemberType types.String `tfsdk:"member_type"`
	MemberID   types.String `tfsdk:"member_id"`
}

func (r *squadMemberResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_squad_member"
}

func (r *squadMemberResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Non-authoritative. Adds one agent or workspace member to a squad; other members of the squad are kept. " +
			"Do not combine with `multica_squad.members` on the same squad: set, that attribute removes this member. " +
			"The leader is a member through `multica_squad.leader_id` and cannot be declared here.\n\n" +
			"Creating the resource fails when the member is already in the squad; import the membership first. " +
			"Destroying it removes the member from the squad. Destroying the squad archives it; the next plan creates this membership again.",
		Attributes: map[string]schema.Attribute{
			"squad_id": schema.StringAttribute{
				Description: "UUID of the squad. Changing it replaces the membership.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"member_type": schema.StringAttribute{
				Description: "What `member_id` names: `agent` or `member` (a person in the workspace). Changing it replaces the membership.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"member_id": schema.StringAttribute{
				Description: "UUID of the agent or workspace member. It must not be the squad's leader. Changing it replaces the membership.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"role": schema.StringAttribute{
				Description: "Free text describing the member's part in the squad. " +
					"Left unset, Terraform does not manage it, so a role written in Multica is kept; a new member then starts with none.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *squadMemberResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"squad_id": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "The UUID of the squad.",
			},
			"member_type": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "`agent` or `member`.",
			},
			"member_id": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "The UUID of the agent or workspace member.",
			},
		},
	}
}

func (r *squadMemberResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

// ValidateConfig rejects a member type the server does not accept.
func (r *squadMemberResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var memberType types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("member_type"), &memberType)...)
	if resp.Diagnostics.HasError() || !isKnown(memberType) {
		return
	}
	if !slices.Contains(squadMemberTypes, memberType.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("member_type"),
			"Invalid squad member type",
			fmt.Sprintf("The member type %q is not supported. Use one of %q.", memberType.ValueString(), squadMemberTypes),
		)
	}
}

// ModifyPlan fails the plan when the member is the squad's leader: the
// leader is always a member, so adding it fails and removing it is refused.
func (r *squadMemberResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.client == nil {
		return
	}
	var plan squadMemberResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || !isKnown(plan.SquadID) || !isKnown(plan.MemberType) || !isKnown(plan.MemberID) {
		return
	}
	if plan.MemberType.ValueString() != string(client.SquadMemberAgent) {
		return
	}
	squad, err := r.client.Squads.Get(ctx, client.SquadID(plan.SquadID.ValueString()))
	// A squad that is gone is left to Create, which reports the server's error.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("squad_id"), "Unable to read squad",
			fmt.Sprintf("Reading squad %q from Multica failed: %s.", plan.SquadID.ValueString(), err))
		return
	}
	if string(squad.LeaderID) == plan.MemberID.ValueString() {
		resp.Diagnostics.AddAttributeError(path.Root("member_id"), "Squad leader declared as a member",
			fmt.Sprintf("Agent %q leads squad %q and is always a member of it. Set it in multica_squad.leader_id only.",
				plan.MemberID.ValueString(), squad.Name))
	}
}

func (r *squadMemberResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan squadMemberResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Adding a member already in the squad is a 409. Check first, so the
	// error can say to import the membership rather than show the conflict.
	squadID, member := squadMemberOf(plan)
	existing, err := r.findMember(ctx, squadID, member)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read squad members",
			fmt.Sprintf("Listing the members of squad %q from Multica failed: %s.", squadID, err),
		)
		return
	}
	if existing != nil {
		resp.Diagnostics.AddError(
			"Already a squad member",
			fmt.Sprintf("The %s %q is already a member of squad %q. "+
				"Import the membership first, then apply to manage it:\n\n  terraform import multica_squad_member.<name> %s/%s/%s",
				member.MemberType, member.MemberID, squadID, squadID, member.MemberType, member.MemberID),
		)
		return
	}

	// An unset role is unknown in the plan; the new member then has none.
	if isKnown(plan.Role) {
		member.Role = plan.Role.ValueString()
	}
	if err := r.client.Squads.AddMember(ctx, squadID, member); err != nil {
		resp.Diagnostics.AddError(
			"Unable to add squad member",
			fmt.Sprintf("Adding %s %q to squad %q in Multica failed: %s.", member.MemberType, member.MemberID, squadID, err),
		)
		return
	}

	written, diags := r.readBack(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &written)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, squadMemberIdentityOf(written))...)
}

func (r *squadMemberResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state squadMemberResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	squadID, member := squadMemberOf(state)
	found, err := r.findMember(ctx, squadID, member)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read squad members",
			fmt.Sprintf("Listing the members of squad %q from Multica failed: %s.", squadID, err),
		)
		return
	}
	if found == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	state.Role = types.StringValue(found.Role)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, squadMemberIdentityOf(state))...)
}

// Update sets the role. It runs only when the configured role changed:
// every other attribute replaces the membership, and an unset role keeps
// the value from state.
func (r *squadMemberResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan squadMemberResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	squadID, member := squadMemberOf(plan)
	member.Role = plan.Role.ValueString()
	if err := r.client.Squads.UpdateMemberRole(ctx, squadID, member); err != nil {
		resp.Diagnostics.AddError(
			"Unable to set squad member role",
			fmt.Sprintf("Setting the role of %s %q in squad %q failed: %s.", member.MemberType, member.MemberID, squadID, err),
		)
		return
	}

	written, diags := r.readBack(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &written)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, squadMemberIdentityOf(written))...)
}

func (r *squadMemberResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state squadMemberResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	squadID, member := squadMemberOf(state)
	err := r.client.Squads.RemoveMember(ctx, squadID, member.MemberType, member.MemberID)
	// A member already gone, alone or with its squad, is what Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to remove squad member",
			fmt.Sprintf("Removing %s %q from squad %q in Multica failed: %s.", member.MemberType, member.MemberID, squadID, err),
		)
	}
}

// ImportState takes either the identity or the ID
// <squad_id>/<member_type>/<member_id>.
func (r *squadMemberResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	var identity squadMemberIdentity
	if req.ID != "" {
		parts := strings.Split(req.ID, "/")
		if len(parts) != 3 || slices.Contains(parts, "") {
			resp.Diagnostics.AddError(
				"Invalid import ID",
				fmt.Sprintf("The import ID %q is not <squad_id>/<member_type>/<member_id>.", req.ID),
			)
			return
		}
		identity = squadMemberIdentity{
			SquadID:    types.StringValue(parts[0]),
			MemberType: types.StringValue(parts[1]),
			MemberID:   types.StringValue(parts[2]),
		}
	} else {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("squad_id"), identity.SquadID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("member_type"), identity.MemberType)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("member_id"), identity.MemberID)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
}

// findMember returns the member named by member's type and ID in squad squadID, or nil when
// the squad is gone or archived, or the member is not in it.
func (r *squadMemberResource) findMember(ctx context.Context, squadID client.SquadID, member client.SquadMember) (*client.SquadMember, error) {
	squad, err := r.client.Squads.Get(ctx, squadID)
	if client.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// An archived squad can still be read, but reads as deleted
	// (docs/code/tf-apply-safety.md §8).
	if squad.ArchivedAt != nil {
		return nil, nil
	}
	members, err := r.client.Squads.ListMembers(ctx, squadID)
	if err != nil {
		return nil, err
	}
	for _, candidate := range members {
		if candidate.MemberType == member.MemberType && candidate.MemberID == member.MemberID {
			return &candidate, nil
		}
	}
	return nil, nil
}

// readBack returns model with the role the server holds, after a write.
// State comes from the server, so a role it did not keep shows as an
// inconsistent result (docs/code/tf-apply-safety.md §4).
func (r *squadMemberResource) readBack(ctx context.Context, model squadMemberResourceModel) (squadMemberResourceModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	squadID, member := squadMemberOf(model)
	found, err := r.findMember(ctx, squadID, member)
	if err != nil {
		diags.AddError("Unable to read squad members", fmt.Sprintf("Listing the members of squad %q from Multica failed: %s.", squadID, err))
		return model, diags
	}
	if found == nil {
		diags.AddError("Squad member not found",
			fmt.Sprintf("The %s %q is not a member of squad %q after the write.", member.MemberType, member.MemberID, squadID))
		return model, diags
	}
	model.Role = types.StringValue(found.Role)
	return model, diags
}

// squadMemberOf returns the squad of model and the member it names,
// without a role; a caller that writes the member sets Role first.
func squadMemberOf(model squadMemberResourceModel) (client.SquadID, client.SquadMember) {
	member := client.SquadMember{
		MemberType: client.SquadMemberType(model.MemberType.ValueString()),
		MemberID:   model.MemberID.ValueString(),
	}
	return client.SquadID(model.SquadID.ValueString()), member
}

// squadMemberIdentityOf returns the identity of the membership model names.
func squadMemberIdentityOf(model squadMemberResourceModel) squadMemberIdentity {
	return squadMemberIdentity{SquadID: model.SquadID, MemberType: model.MemberType, MemberID: model.MemberID}
}

// listSquadMembers is the lister of multica_squad_member: every member of
// every live squad, except the leaders.
func listSquadMembers(ctx context.Context, c *client.Client) ([]listedObject, error) {
	squads, err := c.Squads.List(ctx)
	if err != nil {
		return nil, err
	}
	var objects []listedObject
	for _, squad := range squads {
		if squad.ArchivedAt != nil {
			continue
		}
		members, err := c.Squads.ListMembers(ctx, squad.ID)
		if err != nil {
			return nil, err
		}
		for _, member := range nonLeaderMembers(members, string(squad.LeaderID)) {
			objects = append(objects, listedObject{
				identity: squadMemberIdentity{
					SquadID:    types.StringValue(string(squad.ID)),
					MemberType: types.StringValue(string(member.MemberType)),
					MemberID:   types.StringValue(member.MemberID),
				},
				displayName: squad.Name + " / " + member.MemberID,
			})
		}
	}
	return objects, nil
}
