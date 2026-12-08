package resources

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var (
	_ resource.ResourceWithConfigure      = &labelResource{}
	_ resource.ResourceWithImportState    = &labelResource{}
	_ resource.ResourceWithIdentity       = &labelResource{}
	_ resource.ResourceWithValidateConfig = &labelResource{}
)

// NewLabelResource returns the multica_label resource.
func NewLabelResource() resource.Resource {
	return &labelResource{}
}

// NewLabelListResource returns the multica_label list resource, which finds the
// workspace's objects for `terraform query`.
func NewLabelListResource() list.ListResource {
	return newListResource(&labelResource{}, listLabels)
}

// labelResource manages one Multica label.
type labelResource struct {
	client *client.Client
}

// labelModel maps the multica_label schema.
type labelModel struct {
	ID           types.String `tfsdk:"id"`
	ResourceType types.String `tfsdk:"resource_type"`
	Name         types.String `tfsdk:"name"`
	Description  types.String `tfsdk:"description"`
	Color        types.String `tfsdk:"color"`
}

func (r *labelResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_label"
}

func (r *labelResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A label in the Multica workspace, attachable to issues, agents or skills. " +
			"Destroying the resource deletes the label and removes it from every issue, agent or skill it is attached to, including attachments made in the UI.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "UUID of the label. Also the import ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"resource_type": schema.StringAttribute{
				Description: "What the label can be attached to: `issue`, `agent` or `skill`. Defaults to `issue`. Changing it replaces the label, which removes it from everything it was attached to.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(string(client.LabelResourceIssue)),
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Name, unique among the workspace's labels of the same resource type. At most 32 characters.",
				Required:    true,
			},
			"description": schema.StringAttribute{
				Description:   "Free-text summary. Left unset, Terraform does not manage it and a change made in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"color": schema.StringAttribute{
				Description: "Color as lower-case hex, for example `#3b82f6`.",
				Required:    true,
			},
		},
	}
}

func (r *labelResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *labelResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *labelResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config labelModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if isKnown(config.ResourceType) {
		switch resourceType := client.LabelResourceType(config.ResourceType.ValueString()); resourceType {
		case client.LabelResourceIssue, client.LabelResourceAgent, client.LabelResourceSkill:
		default:
			resp.Diagnostics.AddAttributeError(
				path.Root("resource_type"),
				"Invalid label resource type",
				fmt.Sprintf("The resource type %q is not supported. Use \"issue\", \"agent\" or \"skill\".", resourceType),
			)
		}
	}

	if isKnown(config.Name) && hasSurroundingSpace(config.Name.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("name"),
			"Invalid label name",
			fmt.Sprintf("The name %q starts or ends with whitespace, which Multica removes. Remove it from the configuration.", config.Name.ValueString()),
		)
	}
	if isKnown(config.Description) && hasSurroundingSpace(config.Description.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("description"),
			"Invalid label description",
			"The description starts or ends with whitespace, which Multica removes. Remove it from the configuration.",
		)
	}

	if isKnown(config.Color) && !hexColorPattern.MatchString(config.Color.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("color"),
			"Invalid label color",
			fmt.Sprintf("The color %q is not a lower-case hex color. Write it as \"#\" and six digits 0-9 or a-f, for example \"#3b82f6\".", config.Color.ValueString()),
		)
	}
}

func (r *labelResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan labelModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request := client.CreateLabelRequest{
		ResourceType: client.LabelResourceType(plan.ResourceType.ValueString()),
		Name:         plan.Name.ValueString(),
		Description:  plan.Description.ValueString(),
		Color:        plan.Color.ValueString(),
	}
	label, err := r.client.Labels.Create(ctx, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create label",
			fmt.Sprintf("Creating label %q in Multica failed: %s. Label names must be unique per resource type.", plan.Name.ValueString(), err),
		)
		return
	}

	applyLabel(&plan, label)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *labelResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state labelModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.LabelID(state.ID.ValueString())
	label, err := r.client.Labels.Get(ctx, id)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read label",
			fmt.Sprintf("Reading label %q from Multica failed: %s. Check that the token can access the workspace.", id, err),
		)
		return
	}

	applyLabel(&state, label)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *labelResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config labelModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := plan.Name.ValueString()
	color := plan.Color.ValueString()
	// Left unset, the description is not sent and the server keeps it.
	request := client.UpdateLabelRequest{
		Name:        &name,
		Description: config.Description.ValueStringPointer(),
		Color:       &color,
	}

	id := client.LabelID(state.ID.ValueString())
	label, err := r.client.Labels.Update(ctx, id, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to update label",
			fmt.Sprintf("Updating label %q in Multica failed: %s.", id, err),
		)
		return
	}

	applyLabel(&plan, label)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *labelResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state labelModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.LabelID(state.ID.ValueString())
	err := r.client.Labels.Delete(ctx, id)
	// A label already gone is what Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to delete label",
			fmt.Sprintf("Deleting label %q in Multica failed: %s.", id, err),
		)
	}
}

func (r *labelResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// applyLabel copies what the server returned into model.
func applyLabel(model *labelModel, label *client.Label) {
	model.ID = types.StringValue(string(label.ID))
	model.ResourceType = types.StringValue(string(label.ResourceType))
	model.Name = types.StringValue(label.Name)
	model.Description = types.StringValue(label.Description)
	model.Color = types.StringValue(label.Color)
}

// listLabels is the lister of multica_label.
func listLabels(ctx context.Context, c *client.Client) ([]listedObject, error) {
	var objects []listedObject
	for _, resourceType := range []client.LabelResourceType{client.LabelResourceIssue, client.LabelResourceAgent, client.LabelResourceSkill} {
		labels, err := c.Labels.List(ctx, resourceType)
		if err != nil {
			return nil, err
		}
		for _, label := range labels {
			objects = append(objects, idObject(string(label.ID), label.Name))
		}
	}
	return objects, nil
}
