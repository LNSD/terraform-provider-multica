package datasources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &skillsDataSource{}

// NewSkillsDataSource returns the multica_skills data source.
func NewSkillsDataSource() datasource.DataSource {
	return &skillsDataSource{}
}

// skillsDataSource lists every skill in the workspace, for example to give
// an agent all of them.
type skillsDataSource struct {
	client *client.Client
}

// skillsModel maps the multica_skills schema.
type skillsModel struct {
	Skills []skillModel `tfsdk:"skills"`
}

func (d *skillsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_skills"
}

func (d *skillsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the skills in the workspace.",
		Attributes: map[string]schema.Attribute{
			"skills": schema.ListNestedAttribute{
				Description: "Every skill, in the order the server returns them.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: skillAttributes(),
				},
			},
		},
	}
}

func (d *skillsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *skillsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	skills, err := d.client.Skills.List(ctx)
	if err != nil {
		listError("skills", err, &resp.Diagnostics)
		return
	}

	// Empty, not nil: a nil slice would make the list null in state.
	state := skillsModel{Skills: []skillModel{}}
	for _, skill := range skills {
		state.Skills = append(state.Skills, newSkillModel(skill))
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}
