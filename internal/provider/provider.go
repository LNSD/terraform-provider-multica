// Package provider implements the Multica Terraform provider.
package provider

import (
	"context"
	"fmt"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/datasources"
	"github.com/LNSD/terraform-provider-multica/internal/resources"
)

// Environment variables read when an attribute is not set in the configuration.
const (
	envServerURL = "MULTICA_SERVER_URL"
	envToken     = "MULTICA_TOKEN"
	envWorkspace = "MULTICA_WORKSPACE"
)

var _ provider.ProviderWithListResources = &multicaProvider{}

// multicaProvider is the provider implementation.
type multicaProvider struct {
	// version is "dev" for local builds and the release version otherwise.
	version string
}

// multicaProviderModel maps the provider configuration block.
type multicaProviderModel struct {
	ServerURL types.String `tfsdk:"server_url"`
	Token     types.String `tfsdk:"token"`
	Workspace types.String `tfsdk:"workspace"`
}

// resolvedConfig is the resolved provider configuration. Every field is non-empty
// after Configure has checked it.
type resolvedConfig struct {
	ServerURL string
	Token     string
	Workspace string
}

// New returns a constructor for the provider, as providerserver expects.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &multicaProvider{version: version}
	}
}

func (p *multicaProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "multica"
	resp.Version = p.version
}

func (p *multicaProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manage a Multica workspace as code.",
		Attributes: map[string]schema.Attribute{
			"server_url": schema.StringAttribute{
				Description: "Base URL of the Multica server. Falls back to the `" + envServerURL + "` environment variable.",
				Optional:    true,
			},
			"token": schema.StringAttribute{
				Description: "Personal access token (`mul_...`). Falls back to the `" + envToken + "` environment variable.",
				Optional:    true,
				Sensitive:   true,
			},
			"workspace": schema.StringAttribute{
				Description: "Workspace to manage. Falls back to the `" + envWorkspace + "` environment variable.",
				Optional:    true,
			},
		},
	}
}

func (p *multicaProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var model multicaProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &model)...)
	if resp.Diagnostics.HasError() {
		return
	}

	config := resolvedConfig{
		ServerURL: valueOrEnv(model.ServerURL, envServerURL),
		Token:     valueOrEnv(model.Token, envToken),
		Workspace: valueOrEnv(model.Workspace, envWorkspace),
	}

	requireSet(resp, "server_url", envServerURL, config.ServerURL)
	requireSet(resp, "token", envToken, config.Token)
	requireSet(resp, "workspace", envWorkspace, config.Workspace)
	if resp.Diagnostics.HasError() {
		return
	}

	multicaClient, err := client.New(client.Config{
		ServerURL:   config.ServerURL,
		Token:       config.Token,
		WorkspaceID: client.WorkspaceID(config.Workspace),
		UserAgent:   "terraform-provider-multica/" + p.version,
	})
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create Multica client",
			fmt.Sprintf("Building the Multica API client failed: %s. Check the server_url attribute.", err),
		)
		return
	}

	// Resources reject attributes the server is too old for (see
	// client.Supports). Without a version they cannot, but everything
	// else still works, so a failure here only warns.
	if err := multicaClient.LoadServerVersion(ctx); err != nil {
		resp.Diagnostics.AddWarning(
			"Unable to read the Multica server version",
			fmt.Sprintf("%s. Attributes the server is too old for are not caught at plan time.", err),
		)
	}

	// Resources, list resources and data sources receive the client through their own Configure.
	resp.DataSourceData = multicaClient
	resp.ResourceData = multicaClient
	resp.ListResourceData = multicaClient
}

func (p *multicaProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		resources.NewAgentResource,
		resources.NewAgentMCPServerResource,
		resources.NewAutopilotResource,
		resources.NewFileResource,
		resources.NewIssueStatusResource,
		resources.NewIssueViewResource,
		resources.NewQuickActionResource,
		resources.NewRuntimeProfileResource,
		resources.NewDocResource,
		resources.NewDocFolderResource,
		resources.NewLabelResource,
		resources.NewMCPServerResource,
		resources.NewPropertyResource,
		resources.NewProjectResource,
		resources.NewReposResource,
		resources.NewSkillResource,
		resources.NewSquadResource,
		resources.NewWorkspaceAvatarResource,
		resources.NewWorkspaceSettingsResource,
	}
}

// ListResources returns the list resources `terraform query` uses to find
// existing objects to import. The singletons multica_repos,
// multica_workspace_avatar and multica_workspace_settings have none: an import block covers them. Nor has
// multica_file: Multica has no endpoint that lists a workspace's files.
func (p *multicaProvider) ListResources(_ context.Context) []func() list.ListResource {
	return []func() list.ListResource{
		resources.NewAgentListResource,
		resources.NewAgentMCPServerListResource,
		resources.NewAutopilotListResource,
		resources.NewIssueStatusListResource,
		resources.NewIssueViewListResource,
		resources.NewQuickActionListResource,
		resources.NewRuntimeProfileListResource,
		resources.NewDocListResource,
		resources.NewDocFolderListResource,
		resources.NewLabelListResource,
		resources.NewMCPServerListResource,
		resources.NewPropertyListResource,
		resources.NewProjectListResource,
		resources.NewSkillListResource,
		resources.NewSquadListResource,
	}
}

func (p *multicaProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		datasources.NewAgentDataSource,
		datasources.NewAgentsDataSource,
		datasources.NewAutopilotDataSource,
		datasources.NewIssueStatusDataSource,
		datasources.NewIssueViewDataSource,
		datasources.NewLabelDataSource,
		datasources.NewMCPServerDataSource,
		datasources.NewProjectDataSource,
		datasources.NewQuickActionDataSource,
		datasources.NewPropertyDataSource,
		datasources.NewSkillDataSource,
		datasources.NewSkillsDataSource,
		datasources.NewSquadDataSource,
		datasources.NewRuntimeDataSource,
		datasources.NewRuntimesDataSource,
		datasources.NewMemberDataSource,
		datasources.NewMembersDataSource,
		datasources.NewWorkspaceDataSource,
	}
}

// valueOrEnv returns the configured value, or the environment variable when
// the attribute is null or unknown.
func valueOrEnv(value types.String, envVar string) string {
	if value.IsNull() || value.IsUnknown() {
		return os.Getenv(envVar)
	}
	return value.ValueString()
}

// requireSet adds an error diagnostic when a required setting is empty.
func requireSet(resp *provider.ConfigureResponse, attribute string, envVar string, value string) {
	if value != "" {
		return
	}
	resp.Diagnostics.AddAttributeError(
		path.Root(attribute),
		"Missing "+attribute,
		"Set the "+attribute+" attribute in the provider block or the "+envVar+" environment variable.",
	)
}
