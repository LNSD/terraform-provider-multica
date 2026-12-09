package resources

import (
	"context"
	"fmt"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// docFolderTitleMaxLength is the longest folder title the server accepts, in
// characters.
const docFolderTitleMaxLength = 200

var (
	_ resource.ResourceWithConfigure      = &docFolderResource{}
	_ resource.ResourceWithImportState    = &docFolderResource{}
	_ resource.ResourceWithIdentity       = &docFolderResource{}
	_ resource.ResourceWithValidateConfig = &docFolderResource{}
)

// NewDocFolderResource returns the multica_doc_folder resource.
func NewDocFolderResource() resource.Resource {
	return &docFolderResource{}
}

// NewDocFolderListResource returns the multica_doc_folder list resource, which finds the
// workspace's objects for `terraform query`.
func NewDocFolderListResource() list.ListResource {
	return newListResource(&docFolderResource{}, listDocFolders)
}

// docFolderResource manages one folder of the Multica knowledge base.
type docFolderResource struct {
	client *client.Client
}

// docFolderModel maps the multica_doc_folder schema.
type docFolderModel struct {
	ID       types.String `tfsdk:"id"`
	Title    types.String `tfsdk:"title"`
	ParentID types.String `tfsdk:"parent_id"`
}

func (r *docFolderResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_doc_folder"
}

func (r *docFolderResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A folder in the Multica knowledge base. Destroying it only removes it from Terraform state: " +
			"Multica lets only people signed in to the app delete folders, so the folder stays in the workspace.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "UUID of the folder. Also the import ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"title": schema.StringAttribute{
				Description: "Title, 1 to 200 characters.",
				Required:    true,
			},
			"parent_id": schema.StringAttribute{
				Description: "UUID of the folder this one is in. Changing it moves the folder; `\"\"` puts it at the top level." +
					" Left unset, Terraform does not manage it, so a move made in Multica is kept.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *docFolderResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *docFolderResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *docFolderResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config docFolderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !isKnown(config.Title) {
		return
	}

	title := config.Title.ValueString()
	if hasSurroundingSpace(title) {
		resp.Diagnostics.AddAttributeError(
			path.Root("title"),
			"Invalid folder title",
			fmt.Sprintf("The title %q starts or ends with whitespace, which Multica removes. Remove it from the configuration.", title),
		)
	}
	if length := utf8.RuneCountInString(title); length < 1 || length > docFolderTitleMaxLength {
		resp.Diagnostics.AddAttributeError(
			path.Root("title"),
			"Invalid folder title",
			fmt.Sprintf("The title is %d characters long. Multica accepts 1 to %d.", length, docFolderTitleMaxLength),
		)
	}
}

func (r *docFolderResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan docFolderModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request := client.CreateDocFolderRequest{
		Title:    plan.Title.ValueString(),
		ParentID: docFolderIDPointer(plan.ParentID),
	}
	folder, err := r.client.DocFolders.Create(ctx, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create doc folder",
			fmt.Sprintf("Creating folder %q in Multica failed: %s. Check that parent_id names a folder of the workspace.", request.Title, err),
		)
		return
	}

	applyDocFolder(&plan, folder)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *docFolderResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state docFolderModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.DocFolderID(state.ID.ValueString())
	folder, err := r.client.DocFolders.Get(ctx, id)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read doc folder",
			fmt.Sprintf("Reading folder %q from Multica failed: %s. Check that the token can access the workspace.", id, err),
		)
		return
	}
	applyDocFolder(&state, folder)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *docFolderResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state docFolderModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.DocFolderID(state.ID.ValueString())
	folder := &client.DocFolder{ID: id, ParentID: docFolderIDPointer(state.ParentID), Title: state.Title.ValueString()}
	var err error
	if !plan.Title.Equal(state.Title) {
		folder, err = r.client.DocFolders.Update(ctx, id, client.UpdateDocFolderRequest{Title: plan.Title.ValueString()})
		if err != nil {
			resp.Diagnostics.AddError(
				"Unable to rename doc folder",
				fmt.Sprintf("Renaming folder %q in Multica failed: %s.", id, err),
			)
			return
		}
	}
	if !plan.ParentID.Equal(state.ParentID) {
		renamed := folder
		folder, err = r.client.DocFolders.Move(ctx, id, client.MoveDocFolderRequest{ParentID: docFolderIDPointer(plan.ParentID)})
		if err != nil {
			// A rename that landed is recorded, under the parent the folder
			// is still in.
			applyDocFolder(&plan, renamed)
			resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
			resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
			resp.Diagnostics.AddError(
				"Unable to move doc folder",
				fmt.Sprintf("Moving folder %q in Multica failed: %s. A folder cannot move into itself or one of its subfolders.", id, err),
			)
			return
		}
	}

	applyDocFolder(&plan, folder)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

// Delete only forgets the folder: Multica refuses to delete a folder for a
// personal access token, which is what the provider signs in with.
func (r *docFolderResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state docFolderModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.AddWarning(
		"Doc folder left in Multica",
		fmt.Sprintf("The folder %q (%s) is no longer managed by Terraform but still exists in Multica, because only people signed in to the app can delete folders. Delete it in the app if it is no longer needed.",
			state.Title.ValueString(), state.ID.ValueString()),
	)
}

func (r *docFolderResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// applyDocFolder copies what the server returned into model.
func applyDocFolder(model *docFolderModel, folder *client.DocFolder) {
	model.ID = types.StringValue(string(folder.ID))
	model.Title = types.StringValue(folder.Title)
	model.ParentID = types.StringValue(topLevelAsEmpty(folder.ParentID))
}

// listDocFolders is the lister of multica_doc_folder.
func listDocFolders(ctx context.Context, c *client.Client) ([]listedObject, error) {
	folders, err := c.DocFolders.List(ctx)
	if err != nil {
		return nil, err
	}
	objects := make([]listedObject, len(folders))
	for i, folder := range folders {
		objects[i] = idObject(string(folder.ID), folder.Title)
	}
	return objects, nil
}
