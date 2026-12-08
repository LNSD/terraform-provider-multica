package resources

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var (
	_ resource.ResourceWithConfigure      = &skillResource{}
	_ resource.ResourceWithImportState    = &skillResource{}
	_ resource.ResourceWithIdentity       = &skillResource{}
	_ resource.ResourceWithValidateConfig = &skillResource{}
	_ resource.ResourceWithModifyPlan     = &skillResource{}
)

// NewSkillResource returns the multica_skill resource.
func NewSkillResource() resource.Resource {
	return &skillResource{}
}

// NewSkillListResource returns the multica_skill list resource, which finds the
// workspace's objects for `terraform query`.
func NewSkillListResource() list.ListResource {
	return newListResource(&skillResource{}, listSkills)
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
	SourceDir   types.String `tfsdk:"source_dir"`
	FilesSHA256 types.Map    `tfsdk:"files_sha256"`
}

func (r *skillResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_skill"
}

func (r *skillResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A skill in the Multica workspace: a SKILL.md and its supporting files. Bind it to agents with the `skill_ids` attribute of `multica_agent`. " +
			"Destroying the resource deletes the skill and unbinds it from every agent, including bindings made in the UI.",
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
				Description:   "Free-text summary. Left unset, Terraform does not manage it and a change made in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"content": schema.StringAttribute{
				Description: "Body of the skill's SKILL.md. Use `file` to read it from disk.",
				Required:    true,
			},
			"files": schema.MapAttribute{
				Description: "Supporting files, keyed by their path relative to the skill directory, for example `scripts/run.sh`. " +
					"This is the whole set: a file missing here is deleted from the skill. `SKILL.md` is reserved for `content`. " +
					"Left unset and without `source_dir`, the files on the server are not managed; `{}` deletes every file.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"source_dir": schema.StringAttribute{
				Description: "Directory to read the supporting files from, instead of `files`. Every file under it is uploaded, keyed by its path relative to the directory, " +
					"except a top-level `SKILL.md`, which belongs in `content`. The files are read at plan time and the plan shows their `files_sha256`, not their text.",
				Optional: true,
			},
			"files_sha256": schema.MapAttribute{
				Description: "SHA-256 of each supporting file, hex-encoded and keyed by its path. A changed file shows here as a changed hash.",
				ElementType: types.StringType,
				Computed:    true,
			},
		},
	}
}

func (r *skillResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *skillResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

	if isKnown(config.SourceDir) && !config.Files.IsNull() {
		resp.Diagnostics.AddAttributeError(
			path.Root("source_dir"),
			"Conflicting skill files",
			"Both source_dir and files are set. Keep one: source_dir reads the supporting files from a directory, files lists them inline.",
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

func (r *skillResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// A null plan is a destroy.
	if req.Plan.Raw.IsNull() {
		return
	}
	var plan skillModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// With files unset, UseStateForUnknown plans the files in state, which
	// is wrong when source_dir is set or was just removed.
	var config skillModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.Files.IsNull() {
		switch {
		// State keeps {} while source_dir is set.
		case isKnown(config.SourceDir):
			plan.Files = types.MapValueMust(types.StringType, map[string]attr.Value{})
		// source_dir unknown, or removed: state takes the server's files.
		case config.SourceDir.IsUnknown() || sourceDirInState(ctx, req.State, &resp.Diagnostics):
			plan.Files = types.MapUnknown(types.StringType)
		}
	}

	if plan.SourceDir.IsUnknown() || (plan.SourceDir.IsNull() && !mapFullyKnown(plan.Files)) {
		plan.FilesSHA256 = types.MapUnknown(types.StringType)
		resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
		return
	}
	files, diags := plannedSkillFiles(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	hashes, diags := skillFileHashes(ctx, files)
	resp.Diagnostics.Append(diags...)
	plan.FilesSHA256 = hashes
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

func (r *skillResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config skillModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request := client.CreateSkillRequest{
		Name:        plan.Name.ValueString(),
		Description: plan.Description.ValueString(),
		Content:     plan.Content.ValueString(),
	}
	// Left unset, no files are sent: the server stores none.
	if managesSkillFiles(config) {
		plannedFiles, diags := plannedSkillFileRequests(ctx, plan)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		request.Files = plannedFiles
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
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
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
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *skillResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config skillModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Every attribute is sent except the description and the files, which
	// are sent only when the configuration sets them; the server then
	// replaces all the files.
	name := plan.Name.ValueString()
	content := plan.Content.ValueString()
	request := client.UpdateSkillRequest{
		Name:        &name,
		Description: config.Description.ValueStringPointer(),
		Content:     &content,
	}
	// Left unset, files is not sent and the server keeps its files.
	if managesSkillFiles(config) {
		plannedFiles, diags := plannedSkillFileRequests(ctx, plan)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		request.Files = &plannedFiles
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
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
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
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// sourceDirInState reports whether the skill's state has source_dir set.
func sourceDirInState(ctx context.Context, state tfsdk.State, diags *diag.Diagnostics) bool {
	if state.Raw.IsNull() {
		return false
	}
	var sourceDir types.String
	diags.Append(state.GetAttribute(ctx, path.Root("source_dir"), &sourceDir)...)
	return !sourceDir.IsNull()
}

// managesSkillFiles reports whether the configuration sets files or
// source_dir, so Terraform owns the skill's supporting files.
func managesSkillFiles(config skillModel) bool {
	return !config.Files.IsNull() || !config.SourceDir.IsNull()
}

// plannedSkillFileRequests returns the request's file list for the planned
// files. It is never nil, so a managed update with no files deletes them all.
func plannedSkillFileRequests(ctx context.Context, plan skillModel) ([]client.SkillFileRequest, diag.Diagnostics) {
	files, diags := plannedSkillFiles(ctx, plan)
	if diags.HasError() {
		return nil, diags
	}
	requests, err := skillFiles(files)
	if err != nil {
		diags.AddAttributeError(path.Root("files"), "Invalid skill file path", fmt.Sprintf("%s.", err))
	}
	return requests, diags
}

// skillFiles turns the files attribute into the request's file list. It is
// never nil.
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

// plannedSkillFiles returns the supporting files to send: the files
// attribute, or the files under source_dir. Terraform runs ModifyPlan again
// at apply, so a file edited since the plan already fails the apply there.
func plannedSkillFiles(ctx context.Context, plan skillModel) (map[string]string, diag.Diagnostics) {
	var diags diag.Diagnostics
	var files map[string]string
	if plan.SourceDir.IsNull() {
		diags.Append(plan.Files.ElementsAs(ctx, &files, false)...)
		return files, diags
	}

	files, err := readSkillDir(plan.SourceDir.ValueString())
	if err != nil {
		diags.AddAttributeError(
			path.Root("source_dir"),
			"Unable to read skill files",
			fmt.Sprintf("Reading the supporting files from %q failed: %s. Check that the directory exists and every path under it is a clean relative path, like \"scripts/run.sh\".", plan.SourceDir.ValueString(), err),
		)
	}
	return files, diags
}

// readSkillDir reads every regular file under dir, keyed by its slash path
// relative to dir. A top-level SKILL.md is skipped: it is the skill's content.
func readSkillDir(dir string) (map[string]string, error) {
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(filePath string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		// WalkDir does not follow symlinks; refusing them, and FIFOs or
		// devices, keeps every byte sent inside dir and every read finite.
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%q is not a regular file", filePath)
		}
		rel, err := filepath.Rel(dir, filePath)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if _, err := client.NewSkillFilePath(rel); errors.Is(err, client.ErrReservedSkillFilePath) {
			return nil
		} else if err != nil {
			return fmt.Errorf("file %q: %w", rel, err)
		}
		content, err := os.ReadFile(filePath)
		if err != nil {
			return err
		}
		files[rel] = string(content)
		return nil
	})
	return files, err
}

// mapFullyKnown reports whether m and every value in it are known.
func mapFullyKnown(m types.Map) bool {
	if m.IsUnknown() {
		return false
	}
	for _, value := range m.Elements() {
		if value.IsUnknown() {
			return false
		}
	}
	return true
}

// skillFileHashes maps each file path to the hex SHA-256 of its content.
func skillFileHashes(ctx context.Context, files map[string]string) (types.Map, diag.Diagnostics) {
	hashes := make(map[string]string, len(files))
	for filePath, content := range files {
		sum := sha256.Sum256([]byte(content))
		hashes[filePath] = hex.EncodeToString(sum[:])
	}
	return types.MapValueFrom(ctx, types.StringType, hashes)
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
	hashes, diags := skillFileHashes(ctx, files)
	model.FilesSHA256 = hashes
	// With source_dir the content stays out of state; the hashes track it.
	if !model.SourceDir.IsNull() {
		model.Files = types.MapValueMust(types.StringType, map[string]attr.Value{})
		return diags
	}
	filesValue, filesDiags := types.MapValueFrom(ctx, types.StringType, files)
	model.Files = filesValue
	return append(diags, filesDiags...)
}

// listSkills is the lister of multica_skill.
func listSkills(ctx context.Context, c *client.Client) ([]listedObject, error) {
	skills, err := c.Skills.List(ctx)
	if err != nil {
		return nil, err
	}
	objects := make([]listedObject, len(skills))
	for i, skill := range skills {
		objects[i] = idObject(string(skill.ID), skill.Name)
	}
	return objects, nil
}
