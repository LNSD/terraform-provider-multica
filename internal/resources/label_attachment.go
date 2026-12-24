package resources

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var (
	_ resource.ResourceWithConfigure   = &labelAttachmentResource{}
	_ resource.ResourceWithImportState = &labelAttachmentResource{}
	_ resource.ResourceWithIdentity    = &labelAttachmentResource{}
	_ resource.ResourceWithModifyPlan  = &labelAttachmentResource{}
)

// NewAgentLabelResource returns the multica_agent_label resource.
func NewAgentLabelResource() resource.Resource {
	return &labelAttachmentResource{resourceType: client.LabelResourceAgent}
}

// NewAgentLabelListResource returns the multica_agent_label list resource,
// which finds the workspace's objects for `terraform query`.
func NewAgentLabelListResource() list.ListResource {
	return newListResource(&labelAttachmentResource{resourceType: client.LabelResourceAgent}, listAgentLabels)
}

// NewSkillLabelResource returns the multica_skill_label resource.
func NewSkillLabelResource() resource.Resource {
	return &labelAttachmentResource{resourceType: client.LabelResourceSkill}
}

// NewSkillLabelListResource returns the multica_skill_label list resource,
// which finds the workspace's objects for `terraform query`.
func NewSkillLabelListResource() list.ListResource {
	return newListResource(&labelAttachmentResource{resourceType: client.LabelResourceSkill}, listSkillLabels)
}

// labelAttachmentResource manages one label attached to one agent or skill,
// as its resourceType says. Each attachment is one call, so each is a
// resource of its own (docs/code/tf-apply-safety.md §1).
type labelAttachmentResource struct {
	client *client.Client
	// resourceType is client.LabelResourceAgent or client.LabelResourceSkill:
	// the resource is multica_<resourceType>_label and the object's attribute
	// <resourceType>_id.
	resourceType client.LabelResourceType
}

// agentLabelIdentity is the identity of a multica_agent_label.
type agentLabelIdentity struct {
	AgentID types.String `tfsdk:"agent_id"`
	LabelID types.String `tfsdk:"label_id"`
}

// skillLabelIdentity is the identity of a multica_skill_label.
type skillLabelIdentity struct {
	SkillID types.String `tfsdk:"skill_id"`
	LabelID types.String `tfsdk:"label_id"`
}

func (r *labelAttachmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + r.kind() + "_label"
}

func (r *labelAttachmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	kind := r.kind()
	resp.Schema = schema.Schema{
		Description: fmt.Sprintf("Non-authoritative. Attaches a label (`multica_label` with `resource_type = %q`) to a %s; other labels on the %s are kept. ", kind, kind, kind) +
			fmt.Sprintf("Only the %s's owner or a workspace owner or admin may manage it.\n\n", kind) +
			fmt.Sprintf("Creating the resource fails when the label is already attached to the %s; import the attachment first. ", kind) +
			"Destroying it detaches the label; the label stays. " +
			fmt.Sprintf("Destroying the label detaches it from every %s; the next plan creates this attachment again.", kind),
		Attributes: map[string]schema.Attribute{
			r.ownerAttribute(): schema.StringAttribute{
				Description: fmt.Sprintf("UUID of the %s. Changing it replaces the attachment.", kind),
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"label_id": schema.StringAttribute{
				Description: fmt.Sprintf("UUID of the label. Its `resource_type` must be `%s`. Changing it replaces the attachment.", kind),
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (r *labelAttachmentResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			r.ownerAttribute(): identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       fmt.Sprintf("The UUID of the %s.", r.kind()),
			},
			"label_id": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "The UUID of the label.",
			},
		},
	}
}

func (r *labelAttachmentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

// ModifyPlan fails the plan when the label is known and is not of the
// target's resource type, which the server would refuse with a 404.
func (r *labelAttachmentResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.client == nil {
		return
	}
	var labelID types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("label_id"), &labelID)...)
	if resp.Diagnostics.HasError() || !isKnown(labelID) {
		return
	}
	label, err := r.client.Labels.Get(ctx, client.LabelID(labelID.ValueString()))
	if client.IsNotFound(err) {
		resp.Diagnostics.AddAttributeError(
			path.Root("label_id"),
			"Label not found",
			fmt.Sprintf("No label %q in the workspace.", labelID.ValueString()),
		)
		return
	}
	if err != nil {
		resp.Diagnostics.AddAttributeError(
			path.Root("label_id"),
			"Unable to read label",
			fmt.Sprintf("Reading label %q from Multica failed: %s.", labelID.ValueString(), err),
		)
		return
	}
	if label.ResourceType != r.resourceType {
		resp.Diagnostics.AddAttributeError(
			path.Root("label_id"),
			"Wrong label resource type",
			fmt.Sprintf("Label %q has resource_type %q; a %s takes only labels with resource_type %q.",
				label.Name, label.ResourceType, r.kind(), r.resourceType),
		)
	}
}

func (r *labelAttachmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	ownerID, labelID := r.planIDs(ctx, req.Plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// Attaching a label already attached succeeds and changes nothing, so
	// Terraform would take over an attachment made outside it and detach it
	// on destroy. Refuse rather than adopt it; importing brings it into the
	// plan instead.
	attached, err := r.client.Labels.ListAttached(ctx, r.owner(ownerID))
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read label attachment",
			fmt.Sprintf("Reading the labels of %s %q from Multica failed: %s. Check that the token can access the %s.",
				r.kind(), ownerID.ValueString(), err, r.kind()),
		)
		return
	}
	if client.HasLabel(attached, client.LabelID(labelID.ValueString())) {
		resp.Diagnostics.AddError(
			"Label already attached",
			fmt.Sprintf("Label %q is already attached to %s %q. "+
				"Import the attachment first, then apply to manage it:\n\n  terraform import multica_%s_label.<name> %s/%s",
				labelID.ValueString(), r.kind(), ownerID.ValueString(), r.kind(), ownerID.ValueString(), labelID.ValueString()),
		)
		return
	}

	if err := r.client.Labels.Attach(ctx, r.owner(ownerID), client.LabelID(labelID.ValueString())); err != nil {
		resp.Diagnostics.AddError(
			"Unable to attach label",
			fmt.Sprintf("Attaching label %q to %s %q in Multica failed: %s. The label must be a %s label of the %s's workspace.",
				labelID.ValueString(), r.kind(), ownerID.ValueString(), err, r.kind(), r.kind()),
		)
		return
	}

	r.setState(ctx, &resp.State, resp.Identity, ownerID, labelID, &resp.Diagnostics)
}

func (r *labelAttachmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	ownerID, labelID := r.stateIDs(ctx, req.State, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	attached, err := r.client.Labels.ListAttached(ctx, r.owner(ownerID))
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read label attachment",
			fmt.Sprintf("Reading the labels of %s %q from Multica failed: %s. Check that the token can access the %s.",
				r.kind(), ownerID.ValueString(), err, r.kind()),
		)
		return
	}
	if !client.HasLabel(attached, client.LabelID(labelID.ValueString())) {
		resp.State.RemoveResource(ctx)
		return
	}

	r.setState(ctx, &resp.State, resp.Identity, ownerID, labelID, &resp.Diagnostics)
}

// Update is never called: every attribute requires replacement.
func (r *labelAttachmentResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError(
		"Label attachment cannot be updated",
		"Every attribute of a label attachment requires replacement.",
	)
}

func (r *labelAttachmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	ownerID, labelID := r.stateIDs(ctx, req.State, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.Labels.Detach(ctx, r.owner(ownerID), client.LabelID(labelID.ValueString()))
	// An attachment already gone, with its label or its owner, is what
	// Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to detach label",
			fmt.Sprintf("Detaching label %q from %s %q in Multica failed: %s.", labelID.ValueString(), r.kind(), ownerID.ValueString(), err),
		)
	}
}

// ImportState takes either the identity or the ID <owner_id>/<label_id>.
func (r *labelAttachmentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	ownerID, labelID := types.StringNull(), types.StringNull()
	if req.ID != "" {
		owner, label, ok := strings.Cut(req.ID, "/")
		if !ok || owner == "" || label == "" {
			resp.Diagnostics.AddError(
				"Invalid import ID",
				fmt.Sprintf("The import ID %q is not <%s>/<label_id>.", req.ID, r.ownerAttribute()),
			)
			return
		}
		ownerID, labelID = types.StringValue(owner), types.StringValue(label)
	} else {
		resp.Diagnostics.Append(req.Identity.GetAttribute(ctx, path.Root(r.ownerAttribute()), &ownerID)...)
		resp.Diagnostics.Append(req.Identity.GetAttribute(ctx, path.Root("label_id"), &labelID)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	r.setState(ctx, &resp.State, resp.Identity, ownerID, labelID, &resp.Diagnostics)
}

// kind is "agent" or "skill", the kind of object the label is attached to.
func (r *labelAttachmentResource) kind() string {
	return string(r.resourceType)
}

// ownerAttribute is the name of the attribute holding the owner's UUID:
// agent_id or skill_id.
func (r *labelAttachmentResource) ownerAttribute() string {
	return r.kind() + "_id"
}

// owner is the agent or skill with the UUID ownerID.
func (r *labelAttachmentResource) owner(ownerID types.String) client.LabelOwner {
	if r.resourceType == client.LabelResourceSkill {
		return client.SkillLabelOwner(client.SkillID(ownerID.ValueString()))
	}
	return client.AgentLabelOwner(client.AgentID(ownerID.ValueString()))
}

// planIDs reads the owner and label IDs from the plan.
func (r *labelAttachmentResource) planIDs(ctx context.Context, plan tfsdk.Plan, diags *diag.Diagnostics) (ownerID, labelID types.String) {
	diags.Append(plan.GetAttribute(ctx, path.Root(r.ownerAttribute()), &ownerID)...)
	diags.Append(plan.GetAttribute(ctx, path.Root("label_id"), &labelID)...)
	return ownerID, labelID
}

// stateIDs reads the owner and label IDs from the state.
func (r *labelAttachmentResource) stateIDs(ctx context.Context, state tfsdk.State, diags *diag.Diagnostics) (ownerID, labelID types.String) {
	diags.Append(state.GetAttribute(ctx, path.Root(r.ownerAttribute()), &ownerID)...)
	diags.Append(state.GetAttribute(ctx, path.Root("label_id"), &labelID)...)
	return ownerID, labelID
}

// setState records the attachment of labelID to ownerID in state and
// identity.
func (r *labelAttachmentResource) setState(ctx context.Context, state *tfsdk.State, identity *tfsdk.ResourceIdentity, ownerID, labelID types.String, diags *diag.Diagnostics) {
	diags.Append(state.SetAttribute(ctx, path.Root(r.ownerAttribute()), ownerID)...)
	diags.Append(state.SetAttribute(ctx, path.Root("label_id"), labelID)...)
	diags.Append(identity.SetAttribute(ctx, path.Root(r.ownerAttribute()), ownerID)...)
	diags.Append(identity.SetAttribute(ctx, path.Root("label_id"), labelID)...)
}

// listAgentLabels is the lister of multica_agent_label: every label on
// every agent that is not archived.
func listAgentLabels(ctx context.Context, c *client.Client) ([]listedObject, error) {
	agents, err := c.Agents.List(ctx)
	if err != nil {
		return nil, err
	}
	var objects []listedObject
	for _, agent := range agents {
		if agent.ArchivedAt != nil {
			continue
		}
		labelIDs, err := c.Labels.ListAttached(ctx, client.AgentLabelOwner(agent.ID))
		if err != nil {
			return nil, err
		}
		for _, labelID := range labelIDs {
			objects = append(objects, listedObject{
				identity:    agentLabelIdentity{AgentID: types.StringValue(string(agent.ID)), LabelID: types.StringValue(string(labelID))},
				displayName: agent.Name + " / " + string(labelID),
			})
		}
	}
	return objects, nil
}

// listSkillLabels is the lister of multica_skill_label: every label on
// every skill.
func listSkillLabels(ctx context.Context, c *client.Client) ([]listedObject, error) {
	skills, err := c.Skills.List(ctx)
	if err != nil {
		return nil, err
	}
	var objects []listedObject
	for _, skill := range skills {
		labelIDs, err := c.Labels.ListAttached(ctx, client.SkillLabelOwner(skill.ID))
		if err != nil {
			return nil, err
		}
		for _, labelID := range labelIDs {
			objects = append(objects, listedObject{
				identity:    skillLabelIdentity{SkillID: types.StringValue(string(skill.ID)), LabelID: types.StringValue(string(labelID))},
				displayName: skill.Name + " / " + string(labelID),
			})
		}
	}
	return objects, nil
}
