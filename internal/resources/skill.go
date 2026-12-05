package resources

import (
	"context"
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var (
	_ resource.ResourceWithConfigure      = &skillResource{}
	_ resource.ResourceWithImportState    = &skillResource{}
	_ resource.ResourceWithValidateConfig = &skillResource{}
)

// NewSkillResource returns the multica_skill resource.
func NewSkillResource() resource.Resource {
	return &skillResource{}
}

// skillResource manages one Multica skill and its supporting files.
type skillResource struct {
	client *client.Client
}

// skillModel maps the multica_skill schema.
type skillModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Content     types.String `tfsdk:"content"`
	Files       types.Map    `tfsdk:"files"`
}

func (r *skillResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_skill"
}

func (r *skillResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A skill in the Multica workspace: a SKILL.md and its supporting files. Bind it to agents with the `skill_ids` attribute of `multica_agent`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "UUID of the skill. Also the import ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Name, unique within the workspace.",
				Required:    true,
			},
			"description": schema.StringAttribute{
				Description: "Free-text summary.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"content": schema.StringAttribute{
				Description: "Body of the skill's SKILL.md. Use `file` to read it from disk.",
				Required:    true,
			},
			"files": schema.MapAttribute{
				Description: "Supporting files, keyed by their path relative to the skill directory, for example `scripts/run.sh`. " +
					"This is the whole set: a file missing here is deleted from the skill. `SKILL.md` is reserved for `content`.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Default:     mapdefault.StaticValue(types.MapValueMust(types.StringType, map[string]attr.Value{})),
			},
		},
	}
}

func (r *skillResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// ProviderData is nil until the provider itself is configured.
	if req.ProviderData == nil {
		return
	}
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *skillResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config skillModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if isKnown(config.Name) && config.Name.ValueString() == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("name"),
			"Invalid skill name",
			"The skill name is empty. Give the skill a name.",
		)
	}

	if !isKnown(config.Files) {
		return
	}
	for filePath := range config.Files.Elements() {
		_, err := client.NewSkillFilePath(filePath)
		switch {
		case errors.Is(err, client.ErrReservedSkillFilePath):
			resp.Diagnostics.AddAttributeError(
				path.Root("files"),
				"Invalid skill file path",
				fmt.Sprintf("The file %q is reserved for the skill's main content, and Multica drops it. Put its text in the content attribute instead.", filePath),
			)
		case err != nil:
			resp.Diagnostics.AddAttributeError(
				path.Root("files"),
				"Invalid skill file path",
				fmt.Sprintf("The file %q is not a clean relative path inside the skill directory. Write it like \"scripts/run.sh\": no leading \"/\", no \"..\", \".\" or doubled \"/\", and \"/\" instead of \"\\\".", filePath),
			)
		}
	}
}

func (r *skillResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan skillModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var files map[string]string
	resp.Diagnostics.Append(plan.Files.ElementsAs(ctx, &files, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	plannedFiles, err := skillFiles(files)
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("files"), "Invalid skill file path", fmt.Sprintf("%s.", err))
		return
	}
	request := client.CreateSkillRequest{
		Name:        plan.Name.ValueString(),
		Description: plan.Description.ValueString(),
		Content:     plan.Content.ValueString(),
		Files:       plannedFiles,
	}
	skill, err := r.client.Skills.Create(ctx, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create skill",
			fmt.Sprintf("Creating skill %q in Multica failed: %s. Skill names must be unique in the workspace.", plan.Name.ValueString(), err),
		)
		return
	}

	resp.Diagnostics.Append(applySkill(ctx, &plan, skill)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *skillResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state skillModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.SkillID(state.ID.ValueString())
	skill, err := r.client.Skills.Get(ctx, id)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read skill",
			fmt.Sprintf("Reading skill %q from Multica failed: %s. Check that the token can access the workspace.", id, err),
		)
		return
	}

	resp.Diagnostics.Append(applySkill(ctx, &state, skill)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *skillResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state skillModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var files map[string]string
	resp.Diagnostics.Append(plan.Files.ElementsAs(ctx, &files, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Every attribute is sent, so the request is the whole planned skill,
	// files included: the server replaces them all.
	name := plan.Name.ValueString()
	description := plan.Description.ValueString()
	content := plan.Content.ValueString()
	plannedFiles, err := skillFiles(files)
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("files"), "Invalid skill file path", fmt.Sprintf("%s.", err))
		return
	}
	request := client.UpdateSkillRequest{
		Name:        &name,
		Description: &description,
		Content:     &content,
		Files:       &plannedFiles,
	}

	id := client.SkillID(state.ID.ValueString())
	skill, err := r.client.Skills.Update(ctx, id, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to update skill",
			fmt.Sprintf("Updating skill %q in Multica failed: %s. Only the skill's creator or a workspace admin may update it.", id, err),
		)
		return
	}

	resp.Diagnostics.Append(applySkill(ctx, &plan, skill)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *skillResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state skillModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.SkillID(state.ID.ValueString())
	err := r.client.Skills.Delete(ctx, id)
	// A skill already gone is what Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to delete skill",
			fmt.Sprintf("Deleting skill %q in Multica failed: %s. Only the skill's creator or a workspace admin may delete it.", id, err),
		)
	}
}

func (r *skillResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// skillFiles turns the files attribute into the request's file list. It is
// never nil, so an update with no files deletes them all.
//
// ValidateConfig has already checked every path, so an error here means a
// path was unknown at validation time and turned out invalid.
func skillFiles(files map[string]string) ([]client.SkillFileRequest, error) {
	result := []client.SkillFileRequest{}
	for filePath, content := range files {
		checkedPath, err := client.NewSkillFilePath(filePath)
		if err != nil {
			return nil, err
		}
		result = append(result, client.SkillFileRequest{Path: checkedPath, Content: content})
	}
	return result, nil
}

// applySkill copies what the server returned into model.
func applySkill(ctx context.Context, model *skillModel, skill *client.SkillWithFiles) diag.Diagnostics {
	model.ID = types.StringValue(string(skill.ID))
	model.Name = types.StringValue(skill.Name)
	model.Description = types.StringValue(skill.Description)
	model.Content = types.StringValue(skill.Content)

	files := map[string]string{}
	for _, file := range skill.Files {
		files[file.Path] = file.Content
	}
	filesValue, diags := types.MapValueFrom(ctx, types.StringType, files)
	model.Files = filesValue
	return diags
}
