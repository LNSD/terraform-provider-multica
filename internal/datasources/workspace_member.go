package datasources

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &memberDataSource{}

// NewWorkspaceMemberDataSource returns the multica_workspace_member data
// source.
func NewWorkspaceMemberDataSource() datasource.DataSource {
	return &memberDataSource{typeName: "_workspace_member"}
}

// NewMemberDataSource returns multica_member, the deprecated name of
// multica_workspace_member.
func NewMemberDataSource() datasource.DataSource {
	return &memberDataSource{typeName: "_member", deprecation: deprecationMessage("multica_workspace_member", "multica_member")}
}

// memberDataSource looks up one workspace member by email, so a
// configuration can name a person without hard-coding their UUID.
type memberDataSource struct {
	client      *client.Client
	typeName    string
	deprecation string
}

// memberModel maps the multica_workspace_member schema, and each element of
// multica_workspace_members.members.
type memberModel struct {
	ID     types.String `tfsdk:"id"`
	UserID types.String `tfsdk:"user_id"`
	Email  types.String `tfsdk:"email"`
	Name   types.String `tfsdk:"name"`
	Role   types.String `tfsdk:"role"`
}

func (d *memberDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + d.typeName
}

func (d *memberDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:        deprecationNote(d.deprecation) + "Looks up one member of the workspace by email. Fails when no member or several members match. " + guestsNote,
		Attributes:         memberAttributes(),
		DeprecationMessage: d.deprecation,
	}
	// The lookup key is an input here; every other attribute is computed.
	resp.Schema.Attributes["email"] = schema.StringAttribute{
		Description: "Email address of the member. Compared case-insensitively, because Multica stores emails in lower case.",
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

	members, err := d.client.WorkspaceMembers.ListWithoutGuests(ctx)
	if err != nil {
		listError("members", err, &resp.Diagnostics)
		return
	}

	member, ok := findOne(members, func(member client.Member) bool {
		return strings.EqualFold(member.Email, email)
	}, lookup{Attribute: "email", Kind: "member", Plural: "members", Value: email}, &resp.Diagnostics)
	if !ok {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, newMemberModel(member))...)
}
