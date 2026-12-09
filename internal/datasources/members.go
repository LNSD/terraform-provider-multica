package datasources

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &membersDataSource{}

// NewMembersDataSource returns the multica_members data source.
func NewMembersDataSource() datasource.DataSource {
	return &membersDataSource{}
}

// membersDataSource lists the workspace's members, optionally only those
// with one role.
type membersDataSource struct {
	client *client.Client
}

// membersModel maps the multica_members schema.
type membersModel struct {
	Role    types.String  `tfsdk:"role"`
	Members []memberModel `tfsdk:"members"`
}

func (d *membersDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_members"
}

func (d *membersDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the members of the workspace. " + guestsNote,
		Attributes: map[string]schema.Attribute{
			"role": schema.StringAttribute{
				Description: "Only list members with this role: `owner`, `admin` or `member`.",
				Optional:    true,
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
	role := config.Role.ValueString()
	switch role {
	case "", client.RoleOwner, client.RoleAdmin, client.RoleMember:
	default:
		// An unknown role would match no member and return an empty list,
		// which reads as "nobody has this role" instead of a typo.
		resp.Diagnostics.AddAttributeError(
			path.Root("role"),
			"Invalid role",
			fmt.Sprintf("The role %q is not a workspace role. Set it to owner, admin or member.", role),
		)
		return
	}

	members, err := d.client.Workspaces.ListMembers(ctx)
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
