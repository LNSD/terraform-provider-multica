package datasources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &skillDataSource{}

// NewSkillDataSource returns the multica_skill data source.
func NewSkillDataSource() datasource.DataSource {
	return &skillDataSource{}
}

// skillDataSource looks up one skill by name, for skills managed outside this
// configuration.
type skillDataSource struct {
	client *client.Client
}

// skillModel maps the multica_skill schema, and each element of
// multica_skills.skills.
type skillModel struct {
	Name        types.String `tfsdk:"name"`
	ID          types.String `tfsdk:"id"`
	Description types.String `tfsdk:"description"`
}

func (d *skillDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_skill"
}

func (d *skillDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up one skill in the workspace by name. Fails when no skill or several skills match.",
		Attributes:  skillAttributes(),
	}
	// The lookup key is an input here; every other attribute is computed.
	resp.Schema.Attributes["name"] = schema.StringAttribute{Description: "Name of the skill, unique within the workspace. Compared exactly, case included.", Required: true}
}

func (d *skillDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *skillDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config skillModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := config.Name.ValueString()

	items, err := d.client.Skills.List(ctx)
	if err != nil {
		listError("skills", err, &resp.Diagnostics)
		return
	}

	item, ok := findOne(items, func(item client.Skill) bool { return item.Name == name }, lookup{Attribute: "name", Kind: "skill", Plural: "skills", Value: name}, &resp.Diagnostics)
	if !ok {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, newSkillModel(item))...)
}
