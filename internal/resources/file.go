package resources

import (
	"context"
	"encoding/base64"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var (
	_ resource.ResourceWithConfigure      = &fileResource{}
	_ resource.ResourceWithImportState    = &fileResource{}
	_ resource.ResourceWithIdentity       = &fileResource{}
	_ resource.ResourceWithValidateConfig = &fileResource{}
)

// NewFileResource returns the multica_file resource.
func NewFileResource() resource.Resource {
	return &fileResource{}
}

// fileResource manages one file uploaded to the Multica workspace.
//
// A stored file cannot change, so every input replaces it. The server does
// not return the content, so an imported file has none in state until the
// first apply adopts the configured content (see contentChangeReplaces).
type fileResource struct {
	client *client.Client
}

// fileModel maps the multica_file schema.
type fileModel struct {
	ID            types.String `tfsdk:"id"`
	Filename      types.String `tfsdk:"filename"`
	ContentBase64 types.String `tfsdk:"content_base64"`
	URL           types.String `tfsdk:"url"`
	ContentType   types.String `tfsdk:"content_type"`
	SizeBytes     types.Int64  `tfsdk:"size_bytes"`
}

func (r *fileResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_file"
}

func (r *fileResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keepState := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Description: "A file uploaded to the Multica workspace, for example an image to use as an agent's `avatar_url`. " +
			"A stored file cannot change: changing its name or content uploads a new file and deletes the old one. " +
			"Destroying the resource deletes the file. " +
			"Multica does not return the content of a file, so after an import the first apply takes the configured content " +
			"without uploading it again when its size matches the stored file, and replaces the file when it does not.",
		Attributes: map[string]schema.Attribute{
			"id": idAttribute("file"),
			"filename": schema.StringAttribute{
				Description: "Name the file is uploaded with. Its extension decides the content type; " +
					"an avatar needs an image extension such as `.png`, `.jpg`, `.gif` or `.webp`. Changing it replaces the file.",
				Required:      true,
				PlanModifiers: replace,
			},
			"content_base64": schema.StringAttribute{
				Description: "Content of the file, base64-encoded. Read a local file with `filebase64(\"avatar.png\")`. Changing it replaces the file, except when an imported file takes its first content.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplaceIf(
						contentChangeReplaces,
						"Changing the content uploads a new file, except when an imported file takes its first content.",
						"Changing the content uploads a new file, except when an imported file takes its first content.",
					),
				},
			},
			"url": schema.StringAttribute{
				Description:   "Where the file is stored. Use it as an agent's `avatar_url`.",
				Computed:      true,
				PlanModifiers: keepState,
			},
			"content_type": schema.StringAttribute{
				Description:   "Content type Multica detected for the file.",
				Computed:      true,
				PlanModifiers: keepState,
			},
			"size_bytes": schema.Int64Attribute{
				Description:   "Size of the stored file in bytes.",
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *fileResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *fileResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *fileResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config fileModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if isKnown(config.Filename) && config.Filename.ValueString() == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("filename"),
			"Invalid filename",
			"The filename is empty. Give the file a name with an extension, for example \"avatar.png\".",
		)
	}

	if isKnown(config.ContentBase64) {
		content, err := base64.StdEncoding.DecodeString(config.ContentBase64.ValueString())
		if err != nil {
			resp.Diagnostics.AddAttributeError(
				path.Root("content_base64"),
				"Invalid file content",
				fmt.Sprintf("The content_base64 is not valid base64: %s. Read a local file with filebase64.", err),
			)
		} else if len(content) == 0 {
			resp.Diagnostics.AddAttributeError(
				path.Root("content_base64"),
				"Invalid file content",
				"The content_base64 is empty. Multica does not store empty files.",
			)
		}
	}
}

func (r *fileResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan fileModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// ValidateConfig has checked the encoding once the value is known.
	content, err := base64.StdEncoding.DecodeString(plan.ContentBase64.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(
			path.Root("content_base64"),
			"Invalid file content",
			fmt.Sprintf("The content_base64 is not valid base64: %s. Read a local file with filebase64.", err),
		)
		return
	}

	filename := plan.Filename.ValueString()
	file, err := r.client.Files.Upload(ctx, filename, content)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to upload file",
			fmt.Sprintf("Uploading file %q to Multica failed: %s. Check that the server has file storage configured.", filename, err),
		)
		return
	}

	applyFile(&plan, file)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *fileResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state fileModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.FileID(state.ID.ValueString())
	file, err := r.client.Files.Get(ctx, id)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read file",
			fmt.Sprintf("Reading file %q from Multica failed: %s. Check that the token can access the workspace.", id, err),
		)
		return
	}

	applyFile(&state, file)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

// Update only runs after an import, when the file takes the configured
// content (see contentChangeReplaces). Every other change replaces the file,
// so nothing is sent to the server.
func (r *fileResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state fileModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	state.ContentBase64 = plan.ContentBase64
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *fileResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state fileModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.FileID(state.ID.ValueString())
	err := r.client.Files.Delete(ctx, id)
	// A file already gone is what Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to delete file",
			fmt.Sprintf("Deleting file %q in Multica failed: %s. Only the uploader or a workspace admin may delete it.", id, err),
		)
	}
}

func (r *fileResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// contentChangeReplaces decides whether a change of content_base64 replaces
// the file. It always does, except for an imported file: its state has no
// content, because the server does not return it. The configured content is
// then taken as the file's when its size matches the stored file; the bytes
// themselves cannot be compared.
func contentChangeReplaces(ctx context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
	resp.RequiresReplace = true
	if !req.StateValue.IsNull() || !isKnown(req.PlanValue) {
		return
	}

	var storedSize types.Int64
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("size_bytes"), &storedSize)...)
	content, err := base64.StdEncoding.DecodeString(req.PlanValue.ValueString())
	if err != nil || resp.Diagnostics.HasError() {
		return
	}
	resp.RequiresReplace = int64(len(content)) != storedSize.ValueInt64()
}

// applyFile copies what the server returned into model. The content is not
// returned, so model keeps its own.
func applyFile(model *fileModel, file *client.File) {
	model.ID = types.StringValue(string(file.ID))
	model.Filename = types.StringValue(file.Filename)
	model.URL = types.StringValue(file.URL)
	model.ContentType = types.StringValue(file.ContentType)
	model.SizeBytes = types.Int64Value(file.SizeBytes)
}
