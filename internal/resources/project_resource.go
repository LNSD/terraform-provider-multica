package resources

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// projectResourceTypes are the resource types the server accepts.
// Upstream: validateAndNormalizeResourceRef in
// server/internal/handler/project_resource.go.
var projectResourceTypes = []string{string(client.ProjectResourceGitHubRepo), string(client.ProjectResourceLocalDirectory)}

var (
	_ resource.ResourceWithConfigure      = &projectResourceResource{}
	_ resource.ResourceWithImportState    = &projectResourceResource{}
	_ resource.ResourceWithIdentity       = &projectResourceResource{}
	_ resource.ResourceWithValidateConfig = &projectResourceResource{}
)

// NewProjectResourceResource returns the multica_project_resource resource.
func NewProjectResourceResource() resource.Resource {
	return &projectResourceResource{}
}

// NewProjectResourceListResource returns the multica_project_resource list
// resource, which finds the workspace's objects for `terraform query`.
func NewProjectResourceListResource() list.ListResource {
	return newListResource(&projectResourceResource{}, listProjectResources)
}

// projectResourceResource manages one resource attached to a project.
type projectResourceResource struct {
	client *client.Client
}

// projectResourceModel maps the multica_project_resource schema.
type projectResourceModel struct {
	ID           types.String         `tfsdk:"id"`
	ProjectID    types.String         `tfsdk:"project_id"`
	ResourceType types.String         `tfsdk:"resource_type"`
	ResourceRef  jsontypes.Normalized `tfsdk:"resource_ref"`
	Label        types.String         `tfsdk:"label"`
	Position     types.Int64          `tfsdk:"position"`
}

// projectResourceIdentity is the identity of a project resource: the
// project and the resource's own ID.
type projectResourceIdentity struct {
	ProjectID types.String `tfsdk:"project_id"`
	ID        types.String `tfsdk:"id"`
}

func (r *projectResourceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_resource"
}

func (r *projectResourceResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Non-authoritative. Something a project's agents work in, attached to a project: a GitHub repository or a directory on one machine. " +
			"Other resources attached to the project are kept. " +
			"Destroying the resource detaches it from the project.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "UUID of the project resource.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"project_id": schema.StringAttribute{
				Description: "UUID of the project. Changing it replaces the resource.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"resource_type": schema.StringAttribute{
				MarkdownDescription: "`github_repo` or `local_directory`. Changing it replaces the resource.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"resource_ref": schema.StringAttribute{
				CustomType: jsontypes.NormalizedType{},
				MarkdownDescription: "The resource, as a JSON object; use `jsonencode`. " +
					"For `github_repo`: `url` (required), and optionally `ref` (a branch, tag or commit) and `default_branch_hint`. " +
					"For `local_directory`: `daemon_id`, `local_path`, and optionally `label` and `execution_mode` (`in_place` or `worktree`). " +
					"Write it as Multica stores it, without empty fields or surrounding spaces, or every plan shows a change.",
				Required: true,
			},
			"label": schema.StringAttribute{
				Description: "Display name. Left unset, the resource has none.",
				Optional:    true,
			},
			"position": schema.Int64Attribute{
				Description: "Order among the project's resources. Left unset, a new resource goes after the others and keeps the position it gets.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *projectResourceResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"project_id": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "The UUID of the project.",
			},
			"id": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "The UUID of the project resource.",
			},
		},
	}
}

func (r *projectResourceResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *projectResourceResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config projectResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if isKnown(config.ResourceType) && !slices.Contains(projectResourceTypes, config.ResourceType.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("resource_type"),
			"Invalid project resource type",
			fmt.Sprintf("The resource type %q is not supported. Use one of %q.", config.ResourceType.ValueString(), projectResourceTypes),
		)
	}
	// Multica trims the label and stores an empty one as none.
	if isKnown(config.Label) && (config.Label.ValueString() == "" || hasSurroundingSpace(config.Label.ValueString())) {
		resp.Diagnostics.AddAttributeError(
			path.Root("label"),
			"Invalid project resource label",
			"The label must not be empty or start or end with spaces. Leave it unset for no label.",
		)
	}
}

func (r *projectResourceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan projectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := client.ProjectID(plan.ProjectID.ValueString())
	request := client.CreateProjectResourceRequest{
		ResourceType: client.ProjectResourceType(plan.ResourceType.ValueString()),
		ResourceRef:  json.RawMessage(plan.ResourceRef.ValueString()),
		Label:        plan.Label.ValueStringPointer(),
		Position:     int32Pointer(plan.Position),
	}
	created, err := r.client.Projects.CreateResource(ctx, projectID, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to attach project resource",
			fmt.Sprintf("Attaching a %s resource to project %q failed: %s.", request.ResourceType, projectID, err),
		)
		return
	}

	applyProjectResource(&plan, created)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, projectResourceIdentityOf(plan))...)
}

func (r *projectResourceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state projectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := client.ProjectID(state.ProjectID.ValueString())
	id := client.ProjectResourceID(state.ID.ValueString())
	// There is no endpoint for one resource; it is found in the project's list.
	resources, err := r.client.Projects.ListResources(ctx, projectID)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read project resource",
			fmt.Sprintf("Reading the resources of project %q from Multica failed: %s. Check that the token can see the project.", projectID, err),
		)
		return
	}
	index := slices.IndexFunc(resources, func(found client.ProjectResource) bool { return found.ID == id })
	if index < 0 {
		resp.State.RemoveResource(ctx)
		return
	}

	applyProjectResource(&state, &resources[index])
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, projectResourceIdentityOf(state))...)
}

func (r *projectResourceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state projectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := client.ProjectID(state.ProjectID.ValueString())
	id := client.ProjectResourceID(state.ID.ValueString())
	position := state.Position
	if isKnown(plan.Position) {
		position = plan.Position
	}
	request := client.UpdateProjectResourceRequest{
		ResourceRef: json.RawMessage(plan.ResourceRef.ValueString()),
		Label:       plan.Label.ValueStringPointer(),
		Position:    int32(position.ValueInt64()),
	}
	updated, err := r.client.Projects.UpdateResource(ctx, projectID, id, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to update project resource",
			fmt.Sprintf("Updating resource %q of project %q failed: %s.", id, projectID, err),
		)
		return
	}

	applyProjectResource(&plan, updated)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, projectResourceIdentityOf(plan))...)
}

func (r *projectResourceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state projectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := client.ProjectID(state.ProjectID.ValueString())
	id := client.ProjectResourceID(state.ID.ValueString())
	err := r.client.Projects.DeleteResource(ctx, projectID, id)
	// A resource already gone, alone or with its project, is what Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to detach project resource",
			fmt.Sprintf("Deleting resource %q of project %q failed: %s.", id, projectID, err),
		)
	}
}

// ImportState takes either the identity or the ID <project_id>/<id>.
func (r *projectResourceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	var identity projectResourceIdentity
	if req.ID != "" {
		projectID, id, ok := strings.Cut(req.ID, "/")
		if !ok || projectID == "" || id == "" {
			resp.Diagnostics.AddError(
				"Invalid import ID",
				fmt.Sprintf("The import ID %q is not <project_id>/<id>.", req.ID),
			)
			return
		}
		identity = projectResourceIdentity{ProjectID: types.StringValue(projectID), ID: types.StringValue(id)}
	} else {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), identity.ProjectID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), identity.ID)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
}

// applyProjectResource copies what the server returned into model.
func applyProjectResource(model *projectResourceModel, found *client.ProjectResource) {
	model.ID = types.StringValue(string(found.ID))
	model.ProjectID = types.StringValue(string(found.ProjectID))
	model.ResourceType = types.StringValue(string(found.ResourceType))
	model.ResourceRef = jsontypes.NewNormalizedValue(string(found.ResourceRef))
	model.Label = types.StringPointerValue(found.Label)
	model.Position = types.Int64Value(int64(found.Position))
}

// projectResourceIdentityOf returns the identity of the resource model names.
func projectResourceIdentityOf(model projectResourceModel) projectResourceIdentity {
	return projectResourceIdentity{ProjectID: model.ProjectID, ID: model.ID}
}

// int32Pointer returns value as a request field: nil when it is unset.
func int32Pointer(value types.Int64) *int32 {
	if !isKnown(value) {
		return nil
	}
	v := int32(value.ValueInt64())
	return &v
}

// listProjectResources is the lister of multica_project_resource.
func listProjectResources(ctx context.Context, c *client.Client) ([]listedObject, error) {
	projects, err := c.Projects.List(ctx)
	if err != nil {
		return nil, err
	}
	var objects []listedObject
	for _, project := range projects {
		resources, err := c.Projects.ListResources(ctx, project.ID)
		if err != nil {
			return nil, err
		}
		for _, found := range resources {
			name := string(found.ResourceType)
			if found.Label != nil {
				name = *found.Label
			}
			objects = append(objects, listedObject{
				identity:    projectResourceIdentity{ProjectID: types.StringValue(string(project.ID)), ID: types.StringValue(string(found.ID))},
				displayName: project.Title + " / " + name,
			})
		}
	}
	return objects, nil
}
