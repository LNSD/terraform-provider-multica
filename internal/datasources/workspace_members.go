package datasources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &membersDataSource{}

// NewWorkspaceMembersDataSource returns the multica_workspace_members data
// source.
func NewWorkspaceMembersDataSource() datasource.DataSource {
	return &membersDataSource{typeName: "_workspace_members"}
}

// NewMembersDataSource returns multica_members, the deprecated name of
// multica_workspace_members.
func NewMembersDataSource() datasource.DataSource {
	return &membersDataSource{typeName: "_members", deprecation: deprecationMessage("multica_workspace_members", "multica_members")}
}

// membersDataSource lists the workspace's members, optionally only those
// with one role.
type membersDataSource struct {
	client      *client.Client
	typeName    string
	deprecation string
}

// membersModel maps the multica_workspace_members schema.
type membersModel struct {
	Role    types.String  `tfsdk:"role"`
	Members []memberModel `tfsdk:"members"`
}

func (d *membersDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + d.typeName
}

func (d *membersDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:        deprecationNote(d.deprecation) + "Lists the members of the workspace. " + guestsNote,
		DeprecationMessage: d.deprecation,
		Attributes: map[string]schema.Attribute{
			"role": schema.StringAttribute{
				Description: "Only list members with this role: `owner`, `admin` or `member`.",
				Optional:    true,
				Validators:  []validator.String{stringvalidator.OneOf(string(client.RoleOwner), string(client.RoleAdmin), string(client.RoleMember))},
			},
			"members": schema.ListNestedAttribute{
				Description: "The matching members, in the order the server returns them.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: memberAttributes(),
				},
			},
		},
	}
}

func (d *membersDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *membersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config membersModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	requireNonEmptyFilter(config.Role, "role", &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	role := client.Role(config.Role.ValueString())

	members, err := d.client.WorkspaceMembers.ListWithoutGuests(ctx)
	if err != nil {
		listError("members", err, &resp.Diagnostics)
		return
	}

	// Empty, not nil: a nil slice would make the list null in state.
	config.Members = []memberModel{}
	for _, member := range members {
		if role != "" && member.Role != role {
			continue
		}
		config.Members = append(config.Members, newMemberModel(member))
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, config)...)
}
