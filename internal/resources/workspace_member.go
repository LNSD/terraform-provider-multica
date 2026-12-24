package resources

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// The values of a workspace member's status attribute.
const (
	// workspaceMemberInvited: an invitation is pending.
	workspaceMemberInvited = "invited"
	// workspaceMemberJoined: the person accepted and is a member.
	workspaceMemberJoined = "member"
)

// workspaceMemberRevokes is what Multica does when someone leaves the
// workspace or becomes a guest, as the docs and plan warnings say it.
const workspaceMemberRevokes = "Multica disables the runtimes they own, archives the agents on those runtimes and cancels those agents' running tasks"

// workspaceMemberMaxGuestProjects is how many projects Multica accepts for
// a guest in one request. Upstream: maxGuestProjects in handler/guest.go.
const workspaceMemberMaxGuestProjects = 100

var workspaceMemberRoles = []string{string(client.RoleOwner), string(client.RoleAdmin), string(client.RoleMember), string(client.RoleGuest)}

var (
	_ resource.ResourceWithConfigure      = &workspaceMemberResource{}
	_ resource.ResourceWithImportState    = &workspaceMemberResource{}
	_ resource.ResourceWithIdentity       = &workspaceMemberResource{}
	_ resource.ResourceWithValidateConfig = &workspaceMemberResource{}
	_ resource.ResourceWithModifyPlan     = &workspaceMemberResource{}
)

// NewWorkspaceMemberResource returns the multica_workspace_member resource.
func NewWorkspaceMemberResource() resource.Resource {
	return &workspaceMemberResource{}
}

// NewWorkspaceMemberListResource returns the multica_workspace_member list
// resource, which finds the workspace's members and pending invitations for
// `terraform query`.
func NewWorkspaceMemberListResource() list.ListResource {
	return newListResource(&workspaceMemberResource{}, listWorkspaceMembers)
}

// workspaceMemberResource manages one person's place in the workspace: a
// pending invitation until they accept it, a membership afterwards.
type workspaceMemberResource struct {
	client *client.Client
}

// workspaceMemberModel maps the multica_workspace_member schema.
type workspaceMemberModel struct {
	Email types.String `tfsdk:"email"`
	Role  types.String `tfsdk:"role"`
	// ProjectIDs is a set of project UUIDs, null unless the role is guest.
	ProjectIDs         types.Set    `tfsdk:"project_ids"`
	DeletionProtection types.Bool   `tfsdk:"deletion_protection"`
	Status             types.String `tfsdk:"status"`
	// MemberID and UserID are null while invited; InvitationID is null
	// once a member.
	MemberID     types.String `tfsdk:"member_id"`
	UserID       types.String `tfsdk:"user_id"`
	InvitationID types.String `tfsdk:"invitation_id"`
}

// workspaceMemberIdentity is the identity of a workspace member: the email, which
// names the person both while invited and once a member.
type workspaceMemberIdentity struct {
	Email types.String `tfsdk:"email"`
}

func (r *workspaceMemberResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_workspace_member"
}

func (r *workspaceMemberResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A person in the Multica workspace, with their role and, for a guest, the projects they see. " +
			"The token's user must be an owner or admin.\n\n" +
			"Creating the resource **invites** the person: Multica emails them an invitation, which they accept in Multica; the provider cannot accept it. " +
			"`status` is `invited` until they do, then `member`. The invitation expires after 7 days. " +
			"An invitation that expired, was declined or was revoked reads as gone, so the next apply invites the person again and sends another email. " +
			"Multica limits invitations to 10 per inviting user in 10 minutes, 50 per workspace and 6 per person in 24 hours, and to the plan's member, guest and seat limits; " +
			"an apply over a limit fails with Multica's message and can be repeated later.\n\n" +
			"Multica cannot invite an owner: invite the person as `admin`, and change `role` to `owner` once they are a member. Only an owner can make or change an owner.\n\n" +
			"While the person is invited, a change of `role` or `project_ids` replaces the invitation: it is revoked and a new one is sent. " +
			"Once they are a member, a change of `role` or `project_ids` is made in place. Making a member a guest revokes their access as removing them does, below.\n\n" +
			"Destroying the resource revokes a pending invitation, or removes the member from the workspace. " +
			"Removing a member cannot be undone by the provider: " + workspaceMemberRevokes + ". " +
			"Multica refuses to remove the last owner, and the provider refuses to remove the token's own user.",
		Attributes: map[string]schema.Attribute{
			"email": schema.StringAttribute{
				Description: "Email address of the person, in lower case. Also the import ID. Changing it replaces the workspace member, which invites someone else.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"role": schema.StringAttribute{
				Validators: []validator.String{stringvalidator.OneOf(workspaceMemberRoles...)},
				Description: "What the person may do in the workspace: `owner`, `admin`, `member` or `guest`. A guest sees only the projects in `project_ids`. " +
					"`owner` cannot be invited; it can only be given to a member.",
				Required: true,
			},
			"project_ids": schema.SetAttribute{
				Description: "UUIDs of the projects a guest sees, 1 to 100. Required when `role` is `guest`, not allowed otherwise. " +
					"Multica returns only the projects the token's user can see, so every project here must be one the token's user sees too.",
				ElementType: types.StringType,
				Optional:    true,
			},
			"deletion_protection": deletionProtectionAttribute("workspace member"),
			"status": schema.StringAttribute{
				Description:   "`invited` while the invitation is pending, `member` once the person accepted it.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"member_id": schema.StringAttribute{
				Description:   "UUID of the membership, once the person is a member.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"user_id": schema.StringAttribute{
				Description:   "UUID of the person's user once they are a member: what other objects name a member by, such as `multica_project.lead_id`.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"invitation_id": schema.StringAttribute{
				Description:   "UUID of the pending invitation, while the person is invited.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *workspaceMemberResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"email": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "Email address of the person, in lower case.",
			},
		},
	}
}

func (r *workspaceMemberResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *workspaceMemberResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config workspaceMemberModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if isKnown(config.Email) {
		email := config.Email.ValueString()
		// Multica stores the email trimmed and in lower case; any other
		// spelling would never match what it returns.
		normalized := strings.ToLower(strings.TrimSpace(email))
		if email == "" || email != normalized {
			resp.Diagnostics.AddAttributeError(
				path.Root("email"),
				"Invalid email",
				fmt.Sprintf("The email %q is empty, has upper-case letters, or starts or ends with whitespace. Multica stores emails in lower case: write it as %q.", email, normalized),
			)
		}
	}

	if !isKnown(config.Role) {
		return
	}
	role := config.Role.ValueString()
	if role != string(client.RoleGuest) {
		if !config.ProjectIDs.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("project_ids"),
				"Projects need the guest role",
				fmt.Sprintf("A %s sees every project it is allowed to, so Multica ignores project_ids. Remove project_ids, or set role = \"guest\".", role),
			)
		}
		return
	}
	if config.ProjectIDs.IsNull() {
		resp.Diagnostics.AddAttributeError(
			path.Root("project_ids"),
			"Missing guest projects",
			"A guest sees only the projects it is given. Set project_ids to at least one project.",
		)
		return
	}
	if !config.ProjectIDs.IsUnknown() {
		count := len(config.ProjectIDs.Elements())
		if count == 0 || count > workspaceMemberMaxGuestProjects {
			resp.Diagnostics.AddAttributeError(
				path.Root("project_ids"),
				"Invalid guest projects",
				fmt.Sprintf("project_ids lists %d projects. A guest needs 1 to %d.", count, workspaceMemberMaxGuestProjects),
			)
		}
	}
}

func (r *workspaceMemberResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	creating := req.State.Raw.IsNull()
	destroying := req.Plan.Raw.IsNull()
	if creating && destroying {
		return
	}

	var plan, state workspaceMemberModel
	if !destroying {
		resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	}
	if !creating {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	// Creating, or changing someone still invited, sends an invitation.
	sendsInvitation := creating || (!destroying && state.Status.ValueString() == workspaceMemberInvited)
	if sendsInvitation && plan.Role.ValueString() == string(client.RoleOwner) {
		resp.Diagnostics.AddAttributeError(
			path.Root("role"),
			"Owner cannot be invited",
			"Multica cannot invite someone as owner. Invite them as \"admin\", and change role to \"owner\" once they have accepted.",
		)
	}

	switch {
	case creating:
		// Kept so a create, which has no state, does not reach the member checks below.
	case destroying:
		r.checkDestroy(ctx, state, &resp.Diagnostics)
	case state.Status.ValueString() == workspaceMemberInvited:
		// Multica cannot change an invitation, so it is sent again.
		if !plan.Role.Equal(state.Role) {
			resp.RequiresReplace = append(resp.RequiresReplace, path.Root("role"))
		}
		if !plan.ProjectIDs.Equal(state.ProjectIDs) {
			resp.RequiresReplace = append(resp.RequiresReplace, path.Root("project_ids"))
		}
	default:
		// A new email replaces the resource, and a replace never plans a
		// destroy of its own, so the destroy checks run here.
		if !plan.Email.Equal(state.Email) {
			r.checkDestroy(ctx, state, &resp.Diagnostics)
		}
		if plan.Role.ValueString() == string(client.RoleGuest) && state.Role.ValueString() != string(client.RoleGuest) {
			resp.Diagnostics.AddAttributeWarning(
				path.Root("role"),
				"Making a member a guest revokes their access",
				fmt.Sprintf("When %q becomes a guest, %s. This cannot be undone by changing the role back.", state.Email.ValueString(), workspaceMemberRevokes),
			)
		}
	}
}

func (r *workspaceMemberResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan workspaceMemberModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request := client.CreateInvitationRequest{
		Email: plan.Email.ValueString(),
		Role:  client.Role(plan.Role.ValueString()),
	}
	resp.Diagnostics.Append(plan.ProjectIDs.ElementsAs(ctx, &request.ProjectIDs, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	invitation, err := r.client.WorkspaceMembers.Invite(ctx, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to invite workspace member",
			fmt.Sprintf("Inviting %q to the workspace failed: %s. If they are already a member or already invited, import them with their email instead.", request.Email, err),
		)
		return
	}

	resp.Diagnostics.Append(applyInvitation(ctx, &plan, invitation)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, workspaceMemberIdentity{Email: plan.Email})...)
}

func (r *workspaceMemberResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state workspaceMemberModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	email := state.Email.ValueString()
	member, invitation, err := findWorkspaceMember(ctx, r.client, email)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read workspace member",
			fmt.Sprintf("Reading %q from Multica failed: %s. Check that the token's user is an owner or admin of the workspace.", email, err),
		)
		return
	}
	switch {
	case member != nil:
		resp.Diagnostics.Append(applyWorkspaceMember(ctx, &state, member)...)
	case invitation != nil:
		resp.Diagnostics.Append(applyInvitation(ctx, &state, invitation)...)
	default:
		// Neither a member nor invited: the invitation expired, was declined
		// or revoked, or the member left. The next plan invites them again.
		resp.State.RemoveResource(ctx)
		return
	}
	defaultDeletionProtectionIfNull(&state.DeletionProtection)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, workspaceMemberIdentity{Email: state.Email})...)
}

// Update changes a member in place. ModifyPlan replaces an invitation whose
// role or projects change, so an invited person reaches here only for a
// change of deletion_protection, which lives in state alone.
func (r *workspaceMemberResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state workspaceMemberModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	written := state
	written.DeletionProtection = plan.DeletionProtection
	if state.Status.ValueString() == workspaceMemberJoined {
		member, diags := r.updateMember(ctx, plan, state)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		if member != nil {
			resp.Diagnostics.Append(applyWorkspaceMember(ctx, &written, member)...)
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &written)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, workspaceMemberIdentity{Email: written.Email})...)
}

func (r *workspaceMemberResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state workspaceMemberModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	email := state.Email.ValueString()

	// Revoking an invitation is undone by inviting again, so
	// deletion_protection guards only a member.
	if state.Status.ValueString() == workspaceMemberInvited {
		err := r.client.WorkspaceMembers.RevokeInvitation(ctx, client.InvitationID(state.InvitationID.ValueString()))
		if err != nil && !client.IsNotFound(err) {
			resp.Diagnostics.AddError(
				"Unable to revoke invitation",
				fmt.Sprintf("Revoking the invitation of %q failed: %s.", email, err),
			)
		}
		return
	}

	checkDeletionProtection(state.DeletionProtection, "workspace member", email, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.WorkspaceMembers.Remove(ctx, client.MembershipID(state.MemberID.ValueString()))
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError(
			"Unable to remove workspace member",
			fmt.Sprintf("Removing %q from the workspace failed: %s. Multica keeps at least one owner, and only an owner can remove an owner.", email, err),
		)
	}
}

func (r *workspaceMemberResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("email"), path.Root("email"), req, resp)
}

// checkDestroy fails the plan of a destroy that would remove the token's own
// user, and warns of what removing any other member does.
func (r *workspaceMemberResource) checkDestroy(ctx context.Context, state workspaceMemberModel, diags *diag.Diagnostics) {
	// A nil client is an unconfigured provider.
	if r.client == nil || state.Status.ValueString() != workspaceMemberJoined {
		return
	}
	currentUser, err := r.client.Users.GetCurrentID(ctx)
	if err != nil {
		diags.AddError(
			"Unable to read the token's user",
			fmt.Sprintf("Checking that the destroy does not remove the token's own user failed: %s.", err),
		)
		return
	}
	if string(currentUser) == state.UserID.ValueString() {
		diags.AddError(
			"Cannot remove the token's own user",
			fmt.Sprintf("%q is the user of the provider's token, and removing them would lock the provider out of the workspace. "+
				"Stop managing it with a removed block and lifecycle { destroy = false }, or leave the workspace in Multica.", state.Email.ValueString()),
		)
		return
	}
	if !state.DeletionProtection.ValueBool() {
		diags.AddWarning(
			"Removing a workspace member",
			fmt.Sprintf("Destroying removes %q from the workspace, and %s. Inviting them again does not restore these.", state.Email.ValueString(), workspaceMemberRevokes),
		)
	}
}

// updateMember sends the one call a change of role or projects needs, and
// returns the member Multica answers with, or nil when neither changed.
// A guest's projects go with the role when the member becomes a guest.
func (r *workspaceMemberResource) updateMember(ctx context.Context, plan, state workspaceMemberModel) (*client.Member, diag.Diagnostics) {
	var diags diag.Diagnostics
	var projectIDs []client.ProjectID
	diags.Append(plan.ProjectIDs.ElementsAs(ctx, &projectIDs, false)...)
	if diags.HasError() {
		return nil, diags
	}

	id := client.MembershipID(state.MemberID.ValueString())
	email := state.Email.ValueString()
	switch {
	case !plan.Role.Equal(state.Role):
		request := client.UpdateMemberRoleRequest{Role: client.Role(plan.Role.ValueString()), ProjectIDs: projectIDs}
		member, err := r.client.WorkspaceMembers.UpdateRole(ctx, id, request)
		if err != nil {
			diags.AddError(
				"Unable to change workspace member role",
				fmt.Sprintf("Changing the role of %q to %q failed: %s. Only an owner can make or change an owner, and the workspace keeps at least one.", email, plan.Role.ValueString(), err),
			)
			return nil, diags
		}
		return member, diags
	case !plan.ProjectIDs.Equal(state.ProjectIDs):
		member, err := r.client.WorkspaceMembers.SetProjects(ctx, id, projectIDs)
		if err != nil {
			diags.AddError(
				"Unable to set guest projects",
				fmt.Sprintf("Setting the projects of %q failed: %s. Every project must exist and be visible to the token's user.", email, err),
			)
			return nil, diags
		}
		return member, diags
	}
	return nil, diags
}

// findWorkspaceMember returns the member with email, or else the pending
// invitation to it, or neither. Emails are compared ignoring case: Multica
// lower-cases invitations, but a user's own email may keep its case.
func findWorkspaceMember(ctx context.Context, c *client.Client, email string) (*client.Member, *client.Invitation, error) {
	members, err := c.WorkspaceMembers.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, member := range members {
		if strings.EqualFold(member.Email, email) {
			return &member, nil, nil
		}
	}

	invitations, err := c.WorkspaceMembers.ListInvitations(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, invitation := range invitations {
		if strings.EqualFold(invitation.InviteeEmail, email) {
			return nil, &invitation, nil
		}
	}
	return nil, nil, nil
}

// applyWorkspaceMember copies a member Multica returned into model. The
// email in model is kept: it names the resource, and matches ignoring case.
func applyWorkspaceMember(ctx context.Context, model *workspaceMemberModel, member *client.Member) diag.Diagnostics {
	model.Status = types.StringValue(workspaceMemberJoined)
	model.Role = types.StringValue(string(member.Role))
	model.MemberID = types.StringValue(string(member.ID))
	model.UserID = types.StringValue(string(member.UserID))
	model.InvitationID = types.StringNull()
	projectIDs, diags := guestProjectIDsValue(ctx, member.Role, member.ProjectIDs)
	model.ProjectIDs = projectIDs
	return diags
}

// applyInvitation copies a pending invitation Multica returned into model.
func applyInvitation(ctx context.Context, model *workspaceMemberModel, invitation *client.Invitation) diag.Diagnostics {
	model.Status = types.StringValue(workspaceMemberInvited)
	model.Role = types.StringValue(string(invitation.Role))
	model.MemberID = types.StringNull()
	model.UserID = types.StringNull()
	model.InvitationID = types.StringValue(string(invitation.ID))
	projectIDs, diags := guestProjectIDsValue(ctx, invitation.Role, invitation.ProjectIDs)
	model.ProjectIDs = projectIDs
	return diags
}

// guestProjectIDsValue is the project_ids value for role: the projects of a
// guest, and null for any other role, which has none.
func guestProjectIDsValue(ctx context.Context, role client.Role, projectIDs []client.ProjectID) (types.Set, diag.Diagnostics) {
	if role != client.RoleGuest {
		return types.SetNull(types.StringType), nil
	}
	return types.SetValueFrom(ctx, types.StringType, projectIDs)
}

// listWorkspaceMembers finds every member and pending invitation.
func listWorkspaceMembers(ctx context.Context, c *client.Client) ([]listedObject, error) {
	members, err := c.WorkspaceMembers.List(ctx)
	if err != nil {
		return nil, err
	}
	invitations, err := c.WorkspaceMembers.ListInvitations(ctx)
	if err != nil {
		return nil, err
	}

	var objects []listedObject
	for _, member := range members {
		objects = append(objects, workspaceMemberObject(member.Email))
	}
	for _, invitation := range invitations {
		objects = append(objects, workspaceMemberObject(invitation.InviteeEmail))
	}
	return objects, nil
}

// workspaceMemberObject is the listed object of a workspace member.
func workspaceMemberObject(email string) listedObject {
	return listedObject{identity: workspaceMemberIdentity{Email: types.StringValue(email)}, displayName: email}
}
