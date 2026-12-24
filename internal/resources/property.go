package resources

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// The limits Multica puts on a property, in characters. Upstream:
// maxPropertyNameLen, maxPropertyDescriptionLen.
const (
	propertyNameMaxLength        = 32
	propertyDescriptionMaxLength = 500
)

// propertyTypes are the value types the server accepts. Upstream:
// validPropertyTypes in server/internal/handler/property.go.
var propertyTypes = []string{
	string(client.PropertyText), string(client.PropertyNumber), string(client.PropertySelect),
	string(client.PropertyMultiSelect), string(client.PropertyDate), string(client.PropertyCheckbox),
	string(client.PropertyURL), string(client.PropertyActor), string(client.PropertyMultiActor),
	string(client.PropertyMultiText), string(client.PropertyMultiURL),
}

var (
	_ resource.ResourceWithConfigure      = &propertyResource{}
	_ resource.ResourceWithImportState    = &propertyResource{}
	_ resource.ResourceWithIdentity       = &propertyResource{}
	_ resource.ResourceWithValidateConfig = &propertyResource{}
	_ resource.ResourceWithModifyPlan     = &propertyResource{}
)

// NewPropertyResource returns the multica_property resource.
func NewPropertyResource() resource.Resource {
	return &propertyResource{}
}

// NewPropertyListResource returns the multica_property list resource, which finds the
// workspace's objects for `terraform query`.
func NewPropertyListResource() list.ListResource {
	return newListResource(&propertyResource{}, listProperties)
}

// propertyResource manages one custom issue property definition.
type propertyResource struct {
	client *client.Client
}

// propertyModel maps the multica_property schema.
type propertyModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Type        types.String `tfsdk:"type"`
	Description types.String `tfsdk:"description"`
	Icon        types.String `tfsdk:"icon"`
	// Options is a list of propertyOptionModel, null for a type without
	// options.
	Options types.List `tfsdk:"options"`
}

// propertyOptionModel maps one element of the options list.
type propertyOptionModel struct {
	ID    types.String `tfsdk:"id"`
	Name  types.String `tfsdk:"name"`
	Color types.String `tfsdk:"color"`
}

// propertyOptionType is the object type of an options element.
var propertyOptionType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"id":    types.StringType,
	"name":  types.StringType,
	"color": types.StringType,
}}

func (r *propertyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_property"
}

func (r *propertyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A custom issue property in the Multica workspace: a typed field its issues can carry. " +
			"Managing properties takes a human owner or admin token. " +
			"Destroying the resource archives the property; the values issues hold are kept on the server, " +
			"and the archived property keeps its name, so a new property cannot take that name.",
		Attributes: map[string]schema.Attribute{
			"id": idAttribute("property"),
			"name": schema.StringAttribute{
				Description: "Name, unique in the workspace regardless of case. At most 32 characters. Built-in issue field names such as `status` are reserved.",
				Required:    true,
			},
			"type": schema.StringAttribute{
				Validators:  []validator.String{stringvalidator.OneOf(propertyTypes...)},
				Description: "Value type: `" + strings.Join(propertyTypes, "`, `") + "`. Changing it replaces the property, which also needs a new `name`: the archived property keeps the old one.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"description": schema.StringAttribute{
				Description:   "Free-text summary, at most 500 characters. Left unset, Terraform does not manage it and a change made in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"icon": schema.StringAttribute{
				Description:   "Icon key from Multica's icon catalog, for example `flag` or `bug`. Left unset, Terraform does not manage it and a change made in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"options": schema.ListNestedAttribute{
				Description: "Authoritative. Choices of a `select` or `multi_select` property, at least one; required for those types and not allowed for any other. " +
					"This is the whole list: an option added in Multica is removed on the next apply. " +
					"Options are matched by name: an option keeps its `id` while its name stays. " +
					"Renaming an option removes it and adds a new one, which Multica refuses while an issue uses the old one.",
				Optional: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Description: "UUID of the option, made by Multica. Issue values refer to it.",
							Computed:    true,
						},
						"name": schema.StringAttribute{
							Description: "Name, unique among the property's options regardless of case. At most 32 characters.",
							Required:    true,
						},
						"color": schema.StringAttribute{
							Description: "Color as lower-case hex, for example `#3b82f6`.",
							Required:    true,
						},
					},
				},
			},
		},
	}
}

func (r *propertyResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *propertyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *propertyResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config propertyModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if isKnown(config.Name) {
		name := config.Name.ValueString()
		if length := utf8.RuneCountInString(name); length < 1 || length > propertyNameMaxLength {
			resp.Diagnostics.AddAttributeError(
				path.Root("name"),
				"Invalid property name",
				fmt.Sprintf("The name is %d characters long. Multica accepts 1 to %d.", length, propertyNameMaxLength),
			)
		}
		if hasSurroundingSpace(name) {
			resp.Diagnostics.AddAttributeError(
				path.Root("name"),
				"Invalid property name",
				fmt.Sprintf("The name %q starts or ends with whitespace, which Multica removes. Remove it from the configuration.", name),
			)
		}
	}
	if isKnown(config.Description) {
		description := config.Description.ValueString()
		if length := utf8.RuneCountInString(description); length > propertyDescriptionMaxLength {
			resp.Diagnostics.AddAttributeError(
				path.Root("description"),
				"Invalid property description",
				fmt.Sprintf("The description is %d characters long. Multica accepts at most %d; set \"\" for none.", length, propertyDescriptionMaxLength),
			)
		}
		if hasSurroundingSpace(description) {
			resp.Diagnostics.AddAttributeError(
				path.Root("description"),
				"Invalid property description",
				"The description starts or ends with whitespace, which Multica removes. Remove it from the configuration.",
			)
		}
	}

	if isKnown(config.Icon) && hasSurroundingSpace(config.Icon.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("icon"),
			"Invalid property icon",
			fmt.Sprintf("The icon %q starts or ends with whitespace, which Multica removes. Remove it from the configuration.", config.Icon.ValueString()),
		)
	}

	if isKnown(config.Type) {
		propertyType := config.Type.ValueString()
		switch {
		case propertyTypeHasOptions(propertyType) && config.Options.IsNull():
			resp.Diagnostics.AddAttributeError(
				path.Root("options"),
				"Missing property options",
				fmt.Sprintf("A %s property needs at least one option. Add an options list.", propertyType),
			)
		case !propertyTypeHasOptions(propertyType) && !config.Options.IsNull():
			resp.Diagnostics.AddAttributeError(
				path.Root("options"),
				"Unexpected property options",
				fmt.Sprintf("A %s property has no options. Remove the options list, or use the type select or multi_select.", propertyType),
			)
		}
	}

	if !isKnown(config.Options) {
		return
	}
	var options []propertyOptionModel
	resp.Diagnostics.Append(config.Options.ElementsAs(ctx, &options, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(validatePropertyOptions(options)...)
}

// ModifyPlan gives each planned option the id of the option with the same
// name in state, so a kept option shows no change and keeps its id on
// update. An option whose name is new stays unknown until the server makes
// its id.
func (r *propertyResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// Nothing to match on create or destroy.
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var plan, state propertyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// A type change replaces the property, but the archived old one keeps its
	// name, so the new one under the same name would be refused at apply.
	if isKnown(plan.Type) && isKnown(plan.Name) && plan.Type.ValueString() != state.Type.ValueString() &&
		strings.EqualFold(plan.Name.ValueString(), state.Name.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("type"),
			"Property type cannot change under the same name",
			fmt.Sprintf("Changing the type replaces the property, and the archived property %q keeps its name, so Multica would refuse the replacement. Give the replacement a different name.", state.Name.ValueString()),
		)
		return
	}
	if !isKnown(plan.Options) || !isKnown(state.Options) {
		return
	}

	var planned, current []propertyOptionModel
	resp.Diagnostics.Append(plan.Options.ElementsAs(ctx, &planned, false)...)
	resp.Diagnostics.Append(state.Options.ElementsAs(ctx, &current, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	idByName := map[string]types.String{}
	for _, option := range current {
		idByName[option.Name.ValueString()] = option.ID
	}
	for i := range planned {
		if id, ok := idByName[planned[i].Name.ValueString()]; ok {
			planned[i].ID = id
		}
	}
	options, diags := types.ListValueFrom(ctx, propertyOptionType, planned)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("options"), options)...)
}

func (r *propertyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan propertyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	config, diags := plannedPropertyConfig(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	request := client.CreatePropertyRequest{
		Name:        plan.Name.ValueString(),
		Type:        client.PropertyType(plan.Type.ValueString()),
		Description: plan.Description.ValueString(),
		Icon:        plan.Icon.ValueString(),
		Config:      config,
	}
	property, err := r.client.Properties.Create(ctx, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create property",
			fmt.Sprintf("Creating property %q in Multica failed: %s. Property names must be unique in the workspace, archived properties included, "+
				"and a workspace holds a limited number of active properties.", plan.Name.ValueString(), err),
		)
		return
	}

	resp.Diagnostics.Append(applyProperty(ctx, &plan, property)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *propertyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state propertyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.PropertyID(state.ID.ValueString())
	property, err := r.client.Properties.Get(ctx, id)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read property",
			fmt.Sprintf("Reading property %q from Multica failed: %s. Check that the token can access the workspace.", id, err),
		)
		return
	}
	// Destroying a property archives it. An archived property is gone as far
	// as Terraform is concerned.
	if property.Archived {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(applyProperty(ctx, &state, property)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *propertyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, tfConfig propertyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &tfConfig)...)
	if resp.Diagnostics.HasError() {
		return
	}
	config, diags := plannedPropertyConfig(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := plan.Name.ValueString()
	// Left unset, description and icon are not sent and the server keeps them.
	request := client.UpdatePropertyRequest{
		Name:        &name,
		Description: tfConfig.Description.ValueStringPointer(),
		Icon:        tfConfig.Icon.ValueStringPointer(),
		Config:      config,
	}

	id := client.PropertyID(state.ID.ValueString())
	property, err := r.client.Properties.Update(ctx, id, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to update property",
			fmt.Sprintf("Updating property %q in Multica failed: %s.", id, err),
		)
		return
	}

	resp.Diagnostics.Append(applyProperty(ctx, &plan, property)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *propertyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state propertyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.PropertyID(state.ID.ValueString())
	err := r.client.Properties.Archive(ctx, id)
	// A property already gone is what Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to delete property",
			fmt.Sprintf("Archiving property %q in Multica failed: %s.", id, err),
		)
	}
}

func (r *propertyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// validatePropertyOptions reports what Multica would refuse in an options
// list: none at all, a name with surrounding whitespace, a name used twice
// regardless of case, or a color that is not lower-case hex.
func validatePropertyOptions(options []propertyOptionModel) diag.Diagnostics {
	var diags diag.Diagnostics
	if len(options) == 0 {
		diags.AddAttributeError(
			path.Root("options"),
			"Missing property options",
			"The options list is empty. Add at least one option.",
		)
	}
	seen := map[string]bool{}
	for i, option := range options {
		optionPath := path.Root("options").AtListIndex(i)
		if isKnown(option.Name) {
			name := option.Name.ValueString()
			if hasSurroundingSpace(name) {
				diags.AddAttributeError(
					optionPath.AtName("name"),
					"Invalid option name",
					fmt.Sprintf("The option name %q starts or ends with whitespace, which Multica removes. Remove it from the configuration.", name),
				)
			}
			if seen[strings.ToLower(name)] {
				diags.AddAttributeError(
					optionPath.AtName("name"),
					"Duplicate option name",
					fmt.Sprintf("The option name %q is used twice. Option names must be unique regardless of case.", name),
				)
			}
			seen[strings.ToLower(name)] = true
		}
		if isKnown(option.Color) && !hexColorPattern.MatchString(option.Color.ValueString()) {
			diags.AddAttributeError(
				optionPath.AtName("color"),
				"Invalid option color",
				fmt.Sprintf("The color %q is not a lower-case hex color. Write it as \"#\" and six digits 0-9 or a-f, for example \"#3b82f6\".", option.Color.ValueString()),
			)
		}
	}
	return diags
}

// plannedPropertyConfig is the config to send for plan: nil when the plan
// has no options, otherwise every planned option. A kept option carries the
// id ModifyPlan gave it; a new one carries none, so the server makes one.
func plannedPropertyConfig(ctx context.Context, plan propertyModel) (*client.PropertyConfig, diag.Diagnostics) {
	if plan.Options.IsNull() {
		return nil, nil
	}
	var planned []propertyOptionModel
	diags := plan.Options.ElementsAs(ctx, &planned, false)
	if diags.HasError() {
		return nil, diags
	}
	config := &client.PropertyConfig{Options: make([]client.PropertyOption, len(planned))}
	for i, option := range planned {
		config.Options[i] = client.PropertyOption{
			ID:    client.PropertyOptionID(option.ID.ValueString()),
			Name:  option.Name.ValueString(),
			Color: option.Color.ValueString(),
		}
	}
	return config, diags
}

// applyProperty copies what the server returned into model.
func applyProperty(ctx context.Context, model *propertyModel, property *client.Property) diag.Diagnostics {
	model.ID = types.StringValue(string(property.ID))
	model.Name = types.StringValue(property.Name)
	model.Type = types.StringValue(string(property.Type))
	model.Description = types.StringValue(property.Description)
	model.Icon = types.StringValue(property.Icon)

	if len(property.Config.Options) == 0 {
		model.Options = types.ListNull(propertyOptionType)
		return nil
	}
	options := make([]propertyOptionModel, len(property.Config.Options))
	for i, option := range property.Config.Options {
		options[i] = propertyOptionModel{
			ID:    types.StringValue(string(option.ID)),
			Name:  types.StringValue(option.Name),
			Color: types.StringValue(option.Color),
		}
	}
	list, diags := types.ListValueFrom(ctx, propertyOptionType, options)
	model.Options = list
	return diags
}

// propertyTypeHasOptions reports whether a property of type propertyType
// takes options. Upstream: propertyTypeHasOptions.
func propertyTypeHasOptions(propertyType string) bool {
	return propertyType == string(client.PropertySelect) || propertyType == string(client.PropertyMultiSelect)
}

// listProperties is the lister of multica_property.
func listProperties(ctx context.Context, c *client.Client) ([]listedObject, error) {
	properties, err := c.Properties.List(ctx)
	if err != nil {
		return nil, err
	}
	objects := make([]listedObject, 0, len(properties))
	for _, property := range properties {
		if !property.Archived {
			objects = append(objects, idObject(string(property.ID), property.Name))
		}
	}
	return objects, nil
}
