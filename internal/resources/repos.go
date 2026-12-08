package resources

import (
	"context"
	"fmt"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var (
	_ resource.ResourceWithConfigure      = &reposResource{}
	_ resource.ResourceWithImportState    = &reposResource{}
	_ resource.ResourceWithIdentity       = &reposResource{}
	_ resource.ResourceWithValidateConfig = &reposResource{}
	_ resource.ResourceWithModifyPlan     = &reposResource{}
)

// NewReposResource returns the multica_repos resource.
func NewReposResource() resource.Resource {
	return &reposResource{}
}

// reposResource manages the whole list of Git repositories registered with
// the workspace. Multica only replaces that list as a whole, so the resource
// holds all of it (see docs/code/tf-attrs.md).
type reposResource struct {
	client *client.Client
}

// reposModel maps the multica_repos schema.
type reposModel struct {
	ID    types.String `tfsdk:"id"`
	Repos []repoModel  `tfsdk:"repos"`
}

// repoModel is one entry of the repos attribute.
type repoModel struct {
	URL         types.String `tfsdk:"url"`
	Description types.String `tfsdk:"description"`
}

func (r *reposResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repos"
}

func (r *reposResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The Git repositories registered with the Multica workspace, which its agents can check out. " +
			"The resource owns the whole list: a repository missing here is removed from the workspace, and destroying the resource removes every repository. " +
			"Declare it once per workspace. Creating it fails when the workspace already lists other repositories; import the resource instead. " +
			"Only workspace owners and admins may change it.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "UUID of the workspace. Also the import ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"repos": schema.ListNestedAttribute{
				Description: "The repositories, in the order the workspace lists them.",
				Required:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"url": schema.StringAttribute{
							Description: "http(s) or ssh Git URL, unique within the list.",
							Required:    true,
						},
						"description": schema.StringAttribute{
							Description: "Tells agents what the repository is for. " +
								"Left unset, Terraform does not manage it and a description set in Multica is kept; `\"\"` clears it.",
							Optional: true,
							Computed: true,
						},
					},
				},
			},
		},
	}
}

func (r *reposResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *reposResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *reposResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var reposList types.List
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("repos"), &reposList)...)
	if resp.Diagnostics.HasError() || !isKnown(reposList) {
		return
	}
	var repos []repoModel
	resp.Diagnostics.Append(reposList.ElementsAs(ctx, &repos, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The server trims every value and drops a repeated URL. Either would
	// make the stored list differ from the configuration on every plan.
	seenURLs := map[string]bool{}
	for i, repo := range repos {
		urlPath := path.Root("repos").AtListIndex(i).AtName("url")
		if isKnown(repo.URL) {
			repoURL := repo.URL.ValueString()
			if hasSurroundingSpace(repoURL) {
				resp.Diagnostics.AddAttributeError(urlPath, "Invalid repository URL",
					fmt.Sprintf("The URL %q starts or ends with whitespace, which Multica removes. Remove it from the configuration.", repoURL))
			}
			if seenURLs[repoURL] {
				resp.Diagnostics.AddAttributeError(urlPath, "Duplicate repository URL",
					fmt.Sprintf("The URL %q is listed more than once. Multica keeps only the first entry, so list each repository once.", repoURL))
			}
			seenURLs[repoURL] = true
		}
		if isKnown(repo.Description) && hasSurroundingSpace(repo.Description.ValueString()) {
			resp.Diagnostics.AddAttributeError(path.Root("repos").AtListIndex(i).AtName("description"), "Invalid repository description",
				"The description starts or ends with whitespace, which Multica removes. Remove it from the configuration.")
		}
	}
}

// ModifyPlan plans a description left unset as the one state holds for the
// same URL, so an unrelated change keeps it. Matching by URL, not by list
// index, keeps it right when repositories are added or reordered. A new
// repository's unset description stays unknown until the apply.
func (r *reposResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || req.State.Raw.IsNull() {
		return
	}
	var plan, state, config reposModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || len(config.Repos) != len(plan.Repos) {
		return
	}
	stateDescriptions := map[string]types.String{}
	for _, repo := range state.Repos {
		stateDescriptions[repo.URL.ValueString()] = repo.Description
	}
	for i := range plan.Repos {
		if !config.Repos[i].Description.IsNull() || !isKnown(plan.Repos[i].URL) {
			continue
		}
		if description, ok := stateDescriptions[plan.Repos[i].URL.ValueString()]; ok {
			plan.Repos[i].Description = description
		}
	}
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

func (r *reposResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan reposModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Create would replace whatever the workspace already lists, and the plan
	// shows only additions. Refuse rather than remove repositories added
	// outside Terraform; importing brings them into the plan instead.
	workspaceID := r.client.WorkspaceID()
	workspace, err := r.client.Workspaces.Get(ctx, workspaceID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read repositories",
			fmt.Sprintf("Reading the repositories of workspace %q failed: %s. Check that the token can access the workspace.", workspaceID, err),
		)
		return
	}
	planned := toClientRepos(plan.Repos)
	if len(workspace.Repos) > 0 && !slices.Equal(workspace.Repos, planned) {
		resp.Diagnostics.AddError(
			"Workspace already has repositories",
			fmt.Sprintf("Workspace %q already lists %d repositories that differ from the configuration, and creating the resource would replace them. "+
				"Import the existing list first, then apply to change it:\n\n  terraform import multica_repos.<name> %s", workspaceID, len(workspace.Repos), workspaceID),
		)
		return
	}

	resp.Diagnostics.Append(r.setRepos(ctx, planned)...)
	if resp.Diagnostics.HasError() {
		return
	}

	setRepoDescriptions(plan.Repos, planned)
	plan.ID = types.StringValue(string(workspaceID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *reposResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state reposModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(r.checkWorkspace(state.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}
	workspaceID := r.client.WorkspaceID()
	workspace, err := r.client.Workspaces.Get(ctx, workspaceID)
	// The workspace itself is gone, and its repositories with it.
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read repositories",
			fmt.Sprintf("Reading the repositories of workspace %q failed: %s. Check that the token can access the workspace.", workspaceID, err),
		)
		return
	}

	// Empty, not nil: a nil slice would make the list null in state.
	state.Repos = []repoModel{}
	for _, repo := range workspace.Repos {
		state.Repos = append(state.Repos, repoModel{
			URL:         types.StringValue(repo.URL),
			Description: types.StringValue(repo.Description),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *reposResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state reposModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(r.checkWorkspace(state.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// The plan holds every description ModifyPlan could take from state. The
	// read below is only for the ones it left unknown, a repository new to
	// state: the whole list is written, so it is sent as the server holds it.
	workspaceID := r.client.WorkspaceID()
	workspace, err := r.client.Workspaces.Get(ctx, workspaceID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read repositories",
			fmt.Sprintf("Reading the repositories of workspace %q failed: %s. Check that the token can access the workspace.", workspaceID, err),
		)
		return
	}
	current := map[string]string{}
	for _, repo := range workspace.Repos {
		current[repo.URL] = repo.Description
	}
	planned := toClientRepos(plan.Repos)
	for i := range planned {
		if plan.Repos[i].Description.IsUnknown() {
			planned[i].Description = current[planned[i].URL]
		}
	}
	resp.Diagnostics.Append(r.setRepos(ctx, planned)...)
	if resp.Diagnostics.HasError() {
		return
	}

	setRepoDescriptions(plan.Repos, planned)
	plan.ID = state.ID
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *reposResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state reposModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(r.checkWorkspace(state.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.setRepos(ctx, nil)...)
}

func (r *reposResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// checkWorkspace reports an error when the state belongs to another workspace
// than the one the provider is configured for. Writing anyway would replace
// the repository list of the wrong workspace.
func (r *reposResource) checkWorkspace(stateID types.String) diag.Diagnostics {
	var diags diag.Diagnostics
	workspaceID := client.WorkspaceID(stateID.ValueString())
	if workspaceID != r.client.WorkspaceID() {
		diags.AddError(
			"Repositories of another workspace",
			fmt.Sprintf("The resource holds the repositories of workspace %q, but the provider is configured for workspace %q. Configure the provider for that workspace, or remove the resource from the state and import it with the provider's workspace ID.", workspaceID, r.client.WorkspaceID()),
		)
	}
	return diags
}

// setRepos replaces the workspace's repositories with repos.
func (r *reposResource) setRepos(ctx context.Context, repos []client.WorkspaceRepo) diag.Diagnostics {
	var diags diag.Diagnostics
	if err := r.client.Workspaces.SetRepos(ctx, repos); err != nil {
		diags.AddError(
			"Unable to set repositories",
			fmt.Sprintf("Setting the repositories of workspace %q failed: %s. Only workspace owners and admins may change them.", r.client.WorkspaceID(), err),
		)
	}
	return diags
}

// toClientRepos converts the resource's repositories to the client's type.
func toClientRepos(repos []repoModel) []client.WorkspaceRepo {
	var result []client.WorkspaceRepo
	for _, repo := range repos {
		result = append(result, client.WorkspaceRepo{
			URL:         repo.URL.ValueString(),
			Description: repo.Description.ValueString(),
		})
	}
	return result
}

// setRepoDescriptions stores in repos the descriptions written, which fills
// the ones the plan left unknown.
func setRepoDescriptions(repos []repoModel, written []client.WorkspaceRepo) {
	for i := range repos {
		repos[i].Description = types.StringValue(written[i].Description)
	}
}
