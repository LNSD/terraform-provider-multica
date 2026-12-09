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

// agentLabelTarget is what multica_agent_label attaches labels to.
func agentLabelTarget() labelTarget {
	return labelTarget{
		kind:         "agent",
		resourceType: client.LabelResourceAgent,
		list: func(ctx context.Context, c *client.Client, id string) ([]client.LabelID, error) {
			return c.Labels.ListAgentLabels(ctx, client.AgentID(id))
		},
		attach: func(ctx context.Context, c *client.Client, id string, label client.LabelID) error {
			return c.Labels.AttachToAgent(ctx, client.AgentID(id), label)
		},
		detach: func(ctx context.Context, c *client.Client, id string, label client.LabelID) error {
			return c.Labels.DetachFromAgent(ctx, client.AgentID(id), label)
		},
		identity: func(ownerID, labelID types.String) any {
			return agentLabelIdentity{AgentID: ownerID, LabelID: labelID}
		},
		owners: func(ctx context.Context, c *client.Client) ([]listedOwner, error) {
			agents, err := c.Agents.List(ctx)
			if err != nil {
				return nil, err
			}
			owners := make([]listedOwner, 0, len(agents))
			for _, agent := range agents {
				if agent.ArchivedAt == nil {
					owners = append(owners, listedOwner{id: string(agent.ID), name: agent.Name})
				}
			}
			return owners, nil
		},
	}
}

// skillLabelTarget is what multica_skill_label attaches labels to.
func skillLabelTarget() labelTarget {
	return labelTarget{
		kind:         "skill",
		resourceType: client.LabelResourceSkill,
		list: func(ctx context.Context, c *client.Client, id string) ([]client.LabelID, error) {
			return c.Labels.ListSkillLabels(ctx, client.SkillID(id))
		},
		attach: func(ctx context.Context, c *client.Client, id string, label client.LabelID) error {
			return c.Labels.AttachToSkill(ctx, client.SkillID(id), label)
		},
		detach: func(ctx context.Context, c *client.Client, id string, label client.LabelID) error {
			return c.Labels.DetachFromSkill(ctx, client.SkillID(id), label)
		},
		identity: func(ownerID, labelID types.String) any {
			return skillLabelIdentity{SkillID: ownerID, LabelID: labelID}
		},
		owners: func(ctx context.Context, c *client.Client) ([]listedOwner, error) {
			skills, err := c.Skills.List(ctx)
			if err != nil {
				return nil, err
			}
			owners := make([]listedOwner, len(skills))
			for i, skill := range skills {
				owners[i] = listedOwner{id: string(skill.ID), name: skill.Name}
			}
			return owners, nil
		},
	}
}

var (
	_ resource.ResourceWithConfigure   = &labelAttachmentResource{}
	_ resource.ResourceWithImportState = &labelAttachmentResource{}
	_ resource.ResourceWithIdentity    = &labelAttachmentResource{}
	_ resource.ResourceWithModifyPlan  = &labelAttachmentResource{}
)

// NewAgentLabelResource returns the multica_agent_label resource.
func NewAgentLabelResource() resource.Resource {
	return &labelAttachmentResource{target: agentLabelTarget()}
}

// NewAgentLabelListResource returns the multica_agent_label list resource,
// which finds the workspace's objects for `terraform query`.
func NewAgentLabelListResource() list.ListResource {
	r := &labelAttachmentResource{target: agentLabelTarget()}
	return newListResource(r, r.listAttachments)
}

// NewSkillLabelResource returns the multica_skill_label resource.
func NewSkillLabelResource() resource.Resource {
	return &labelAttachmentResource{target: skillLabelTarget()}
}

// NewSkillLabelListResource returns the multica_skill_label list resource,
// which finds the workspace's objects for `terraform query`.
func NewSkillLabelListResource() list.ListResource {
	r := &labelAttachmentResource{target: skillLabelTarget()}
	return newListResource(r, r.listAttachments)
}

// labelAttachmentResource manages one label attached to one agent or skill,
// as its target says. Each attachment is one call, so each is a resource of
// its own (docs/code/tf-apply-safety.md §1).
type labelAttachmentResource struct {
	client *client.Client
	target labelTarget
}

// labelTarget is the kind of object a label attachment resource attaches
// labels to, and its endpoints. id is the object's UUID.
type labelTarget struct {
	// kind is "agent" or "skill": the resource is multica_<kind>_label and
	// the object's attribute <kind>_id.
	kind         string
	resourceType client.LabelResourceType
	list         func(ctx context.Context, c *client.Client, id string) ([]client.LabelID, error)
	attach       func(ctx context.Context, c *client.Client, id string, label client.LabelID) error
	detach       func(ctx context.Context, c *client.Client, id string, label client.LabelID) error
	// owners returns the objects `terraform query` looks for labels on.
	owners func(ctx context.Context, c *client.Client) ([]listedOwner, error)
	// identity returns the identity value of an attachment, for a lister.
	identity func(ownerID, labelID types.String) any
}

// listedOwner is an object a lister reads the labels of.
type listedOwner struct {
	id   string
	name string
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
	resp.TypeName = req.ProviderTypeName + "_" + r.target.kind + "_label"
}

func (r *labelAttachmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	kind := r.target.kind
	resp.Schema = schema.Schema{
		Description: fmt.Sprintf("Non-authoritative. Attaches a label (`multica_label` with `resource_type = %q`) to a %s; other labels on the %s are kept. ", kind, kind, kind) +
			fmt.Sprintf("Only the %s's owner or a workspace owner or admin may manage it.\n\n", kind) +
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
				Description:       fmt.Sprintf("The UUID of the %s.", r.target.kind),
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
	if resp.Diagnostics.HasError() || labelID.IsUnknown() || labelID.IsNull() {
		return
	}
	label, err := r.client.Labels.Get(ctx, client.LabelID(labelID.ValueString()))
	if client.IsNotFound(err) {
		resp.Diagnostics.AddAttributeError(path.Root("label_id"), "Label not found",
			fmt.Sprintf("No label %q in the workspace.", labelID.ValueString()))
		return
	}
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("label_id"), "Unable to read label",
			fmt.Sprintf("Reading label %q from Multica failed: %s.", labelID.ValueString(), err))
		return
	}
	if label.ResourceType != r.target.resourceType {
		resp.Diagnostics.AddAttributeError(path.Root("label_id"), "Wrong label resource type",
			fmt.Sprintf("Label %q has resource_type %q; a %s takes only labels with resource_type %q.",
				label.Name, label.ResourceType, r.target.kind, r.target.resourceType))
	}
}

func (r *labelAttachmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	ownerID, labelID := r.ids(ctx, req.Plan.GetAttribute, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.target.attach(ctx, r.client, ownerID.ValueString(), client.LabelID(labelID.ValueString())); err != nil {
		resp.Diagnostics.AddError(
			"Unable to attach label",
			fmt.Sprintf("Attaching label %q to %s %q in Multica failed: %s. The label must be a %s label of the %s's workspace.",
				labelID.ValueString(), r.target.kind, ownerID.ValueString(), err, r.target.kind, r.target.kind),
		)
		return
	}

	r.setState(ctx, &resp.State, resp.Identity, ownerID, labelID, &resp.Diagnostics)
}

func (r *labelAttachmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	ownerID, labelID := r.ids(ctx, req.State.GetAttribute, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	attached, err := r.target.list(ctx, r.client, ownerID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read label attachment",
			fmt.Sprintf("Reading the labels of %s %q from Multica failed: %s. Check that the token can access the %s.",
				r.target.kind, ownerID.ValueString(), err, r.target.kind),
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
	resp.Diagnostics.AddError("Label attachment cannot be updated", "Every attribute of a label attachment requires replacement.")
}

func (r *labelAttachmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	ownerID, labelID := r.ids(ctx, req.State.GetAttribute, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.target.detach(ctx, r.client, ownerID.ValueString(), client.LabelID(labelID.ValueString()))
	// An attachment already gone, with its label or its owner, is what
	// Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to detach label",
			fmt.Sprintf("Detaching label %q from %s %q in Multica failed: %s.", labelID.ValueString(), r.target.kind, ownerID.ValueString(), err),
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

// ownerAttribute is the name of the attribute holding the owner's UUID:
// agent_id or skill_id.
func (r *labelAttachmentResource) ownerAttribute() string {
	return r.target.kind + "_id"
}

// attributeGetter is the GetAttribute method of a plan or state.
type attributeGetter func(ctx context.Context, p path.Path, target any) diag.Diagnostics

// ids reads the owner and label IDs through get.
func (r *labelAttachmentResource) ids(ctx context.Context, get attributeGetter, diags *diag.Diagnostics) (ownerID, labelID types.String) {
	diags.Append(get(ctx, path.Root(r.ownerAttribute()), &ownerID)...)
	diags.Append(get(ctx, path.Root("label_id"), &labelID)...)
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

// listAttachments is the lister of the resource: every label on every
// object of the target's kind.
func (r *labelAttachmentResource) listAttachments(ctx context.Context, c *client.Client) ([]listedObject, error) {
	owners, err := r.target.owners(ctx, c)
	if err != nil {
		return nil, err
	}
	var objects []listedObject
	for _, owner := range owners {
		labelIDs, err := r.target.list(ctx, c, owner.id)
		if err != nil {
			return nil, err
		}
		for _, labelID := range labelIDs {
			objects = append(objects, listedObject{
				identity:    r.target.identity(types.StringValue(owner.id), types.StringValue(string(labelID))),
				displayName: owner.name + " / " + string(labelID),
			})
		}
	}
	return objects, nil
}
