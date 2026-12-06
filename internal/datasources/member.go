package datasources

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &memberDataSource{}

// NewMemberDataSource returns the multica_member data source.
func NewMemberDataSource() datasource.DataSource {
	return &memberDataSource{}
}

// memberDataSource looks up one workspace member by email, so a
// configuration can name a person without hard-coding their UUID.
type memberDataSource struct {
	client *client.Client
}

// memberModel maps the multica_member schema, and each element of
// multica_members.members.
type memberModel struct {
	ID     types.String `tfsdk:"id"`
	UserID types.String `tfsdk:"user_id"`
	Email  types.String `tfsdk:"email"`
	Name   types.String `tfsdk:"name"`
	Role   types.String `tfsdk:"role"`
}

func (d *memberDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_member"
}

func (d *memberDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up one member of the workspace by email. Fails when no member matches. " + guestsNote,
		Attributes:  memberAttributes(),
	}
	// The lookup key is an input here; every other attribute is computed.
	resp.Schema.Attributes["email"] = schema.StringAttribute{
		Description: "Email address of the member. Compared case-insensitively.",
		Required:    true,
	}
}

func (d *memberDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *memberDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config memberModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	email := config.Email.ValueString()

	members, err := d.client.Workspaces.ListMembers(ctx)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to list members",
			fmt.Sprintf("Listing workspace members from Multica failed: %s. Check that the token can access the workspace.", err),
		)
		return
	}

	for _, member := range members {
		if strings.EqualFold(member.Email, email) {
			resp.Diagnostics.Append(resp.State.Set(ctx, newMemberModel(member))...)
			return
		}
	}

	resp.Diagnostics.AddAttributeError(
		path.Root("email"),
		"Member not found",
		fmt.Sprintf("No member of the workspace has the email %q. Check the address in the Multica members page.", email),
	)
}
