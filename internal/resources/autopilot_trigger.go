package resources

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// webhookProviders are the webhook providers the server accepts.
// Upstream: isAllowedWebhookProvider in
// server/internal/handler/autopilot_webhook.go.
var webhookProviders = []string{string(client.WebhookProviderGeneric), string(client.WebhookProviderGitHub)}

var (
	_ resource.ResourceWithConfigure      = &autopilotTriggerResource{}
	_ resource.ResourceWithImportState    = &autopilotTriggerResource{}
	_ resource.ResourceWithIdentity       = &autopilotTriggerResource{}
	_ resource.ResourceWithValidateConfig = &autopilotTriggerResource{}
)

// NewAutopilotTriggerResource returns the multica_autopilot_trigger resource.
func NewAutopilotTriggerResource() resource.Resource {
	return &autopilotTriggerResource{}
}

// NewAutopilotTriggerListResource returns the multica_autopilot_trigger list
// resource, which finds the workspace's objects for `terraform query`.
func NewAutopilotTriggerListResource() list.ListResource {
	return newListResource(&autopilotTriggerResource{}, listAutopilotTriggers)
}

// autopilotTriggerResource manages one trigger of an autopilot.
type autopilotTriggerResource struct {
	client *client.Client
}

// autopilotTriggerModel maps the multica_autopilot_trigger schema.
type autopilotTriggerModel struct {
	ID             types.String `tfsdk:"id"`
	AutopilotID    types.String `tfsdk:"autopilot_id"`
	Kind           types.String `tfsdk:"kind"`
	CronExpression types.String `tfsdk:"cron_expression"`
	Timezone       types.String `tfsdk:"timezone"`
	Label          types.String `tfsdk:"label"`
	ProviderName   types.String `tfsdk:"provider_name"`
	EventFilters   types.List   `tfsdk:"event_filters"`
	Enabled        types.Bool   `tfsdk:"enabled"`
	WebhookPath    types.String `tfsdk:"webhook_path"`
	WebhookURL     types.String `tfsdk:"webhook_url"`

	SigningSecretWO        types.String `tfsdk:"signing_secret_wo"`
	SigningSecretWOVersion types.Int64  `tfsdk:"signing_secret_wo_version"`
}

// minSigningSecretLength is the shortest signing secret the server accepts.
// Upstream: SetAutopilotTriggerSigningSecret in
// server/internal/handler/autopilot.go.
const minSigningSecretLength = 16

// eventFilterType is the object type of an event_filters element.
var eventFilterType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"event":   types.StringType,
	"actions": types.ListType{ElemType: types.StringType},
}}

// eventFilterModel maps an event_filters element.
type eventFilterModel struct {
	Event   types.String `tfsdk:"event"`
	Actions types.List   `tfsdk:"actions"`
}

// autopilotTriggerIdentity is the identity of a trigger: the autopilot and
// the trigger's own ID.
type autopilotTriggerIdentity struct {
	AutopilotID types.String `tfsdk:"autopilot_id"`
	ID          types.String `tfsdk:"id"`
}

func (r *autopilotTriggerResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_autopilot_trigger"
}

// Schema leaves two things out on purpose; the description says so too.
//
//   - Token rotation (POST .../rotate-webhook-token) is a one-off action, not
//     state: Terraform cannot express "rotate now". Replacing the resource
//     (terraform apply -replace) gives the new trigger a new token, and
//     webhook_url follows. Only the trigger ID changes, and nothing depends
//     on it.
//   - Payload conditions are not modelled until someone needs them.
//     event_filters is sent only when configured, so conditions set
//     elsewhere survive unrelated changes.
func (r *autopilotTriggerResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "What fires an autopilot: a cron schedule, or a webhook that an outside service calls. " +
			"Destroying the resource deletes the trigger; the autopilot's run history is kept.\n\n" +
			"Not managed, on purpose:\n\n" +
			"- **Rotating the webhook token.** Rotation is a one-off action, not state, so Terraform cannot express it. " +
			"To get a new token, run `terraform apply -replace=multica_autopilot_trigger.<name>`: the new trigger has a new token, " +
			"and anything that reads `webhook_url` follows. Only the trigger ID changes, and nothing depends on it.\n" +
			"- **Payload conditions** of the event filters. They are not modelled until someone needs them; " +
			"see `event_filters` for how conditions set elsewhere are kept.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   "UUID of the trigger.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"autopilot_id": schema.StringAttribute{
				Description:   "UUID of the autopilot the trigger fires. Changing it replaces the trigger.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"kind": schema.StringAttribute{
				MarkdownDescription: "`schedule` or `webhook`. Changing it replaces the trigger.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.OneOf(string(client.AutopilotTriggerSchedule), string(client.AutopilotTriggerWebhook))},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"cron_expression": schema.StringAttribute{
				MarkdownDescription: "Five-field cron schedule, such as `0 9 * * 1-5`. Required for a `schedule` trigger, not allowed on a `webhook` one.",
				Optional:            true,
			},
			"timezone": schema.StringAttribute{
				MarkdownDescription: "IANA time zone of the schedule, such as `Europe/Madrid`. Only for a `schedule` trigger." +
					" Left unset, Terraform does not manage it, so a time zone set in Multica is kept; a new trigger runs in UTC. `\"\"` clears it, back to UTC.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"label": schema.StringAttribute{
				MarkdownDescription: "Display name." +
					" Left unset, Terraform does not manage it, so a label set in Multica is kept; a new trigger has none. `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"provider_name": schema.StringAttribute{
				MarkdownDescription: "Who calls a `webhook` trigger: `generic` (the default; the URL is the credential) or `github` (signed deliveries, deduplicated by delivery ID). " +
					"Not allowed on a `schedule` trigger. Changing it replaces the trigger.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplaceIfConfigured(),
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{stringvalidator.OneOf(webhookProviders...)},
			},
			"event_filters": schema.ListNestedAttribute{
				MarkdownDescription: "Events a `webhook` trigger accepts; any event when there are none. " +
					"Left unset, the filters on the server are not managed; `[]` removes them. Not allowed on a `schedule` trigger. " +
					"Payload conditions set outside Terraform are not shown, and are lost when the filters are changed here.",
				Optional: true,
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"event": schema.StringAttribute{
							MarkdownDescription: "Event name, such as GitHub's `pull_request`.",
							Required:            true,
						},
						"actions": schema.ListAttribute{
							MarkdownDescription: "Actions of the event to accept, such as `opened`. Left unset, every action.",
							ElementType:         types.StringType,
							Optional:            true,
						},
					},
				},
				PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()},
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the trigger fires." +
					" Left unset, Terraform does not manage it, so a trigger turned off or on in Multica stays so; a new trigger is enabled.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"signing_secret_wo": schema.StringAttribute{
				MarkdownDescription: "Write-only HMAC secret a `webhook` trigger checks each delivery's `X-Hub-Signature-256` header against; " +
					"give the same value to the calling service, such as GitHub's webhook secret. At least 16 characters. " +
					"Not allowed on a `schedule` trigger. Sent on create and when `signing_secret_wo_version` changes; never stored in state. " +
					"Removing it leaves the secret on the server. Left unset, the secret on the server is not managed. " +
					"Needs Terraform 1.11 or OpenTofu 1.11, and `signing_secret_wo_version`.",
				Optional:  true,
				WriteOnly: true,
				Sensitive: true,
			},
			"signing_secret_wo_version": writeOnlyVersionAttribute("signing_secret_wo"),
			"webhook_path": schema.StringAttribute{
				MarkdownDescription: "Path a `webhook` trigger listens on, under the server's URL. It holds the trigger's token: anyone who has it can fire the autopilot.",
				Computed:            true,
				Sensitive:           true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"webhook_url": schema.StringAttribute{
				MarkdownDescription: "Full URL of a `webhook` trigger, to give to the calling service. Null when the server has no public URL configured; use `webhook_path` then. It holds the trigger's token.",
				Computed:            true,
				Sensitive:           true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *autopilotTriggerResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"autopilot_id": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "The UUID of the autopilot.",
			},
			"id": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "The UUID of the trigger.",
			},
		},
	}
}

func (r *autopilotTriggerResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *autopilotTriggerResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config autopilotTriggerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	validateTriggerStrings(config, &resp.Diagnostics)
	validateEventFilters(ctx, config.EventFilters, &resp.Diagnostics)
	validateTriggerKind(config, &resp.Diagnostics)
	// There is no stored signing secret: the server never returns it.
	validateWriteOnly(types.StringNull(), config.SigningSecretWO, config.SigningSecretWOVersion, "signing_secret", &resp.Diagnostics)
	validateSigningSecret(config.SigningSecretWO, &resp.Diagnostics)
}

// validateSigningSecret rejects a secret the server would refuse. The server
// trims it first, and takes an empty one as clearing the secret, which
// removing signing_secret_wo does not do.
func validateSigningSecret(value types.String, diags *diag.Diagnostics) {
	if !isKnown(value) {
		return
	}
	if len(strings.TrimSpace(value.ValueString())) < minSigningSecretLength {
		diags.AddAttributeError(
			path.Root("signing_secret_wo"),
			"Signing secret too short",
			fmt.Sprintf("The signing secret must be at least %d characters, not counting leading and trailing spaces.", minSigningSecretLength),
		)
	}
}

// namedValue is an attribute value with its name, for checks that run over
// several attributes in schema order.
type namedValue struct {
	attribute string
	value     attr.Value
}

// validateTriggerStrings rejects an empty cron expression, which a schedule
// trigger cannot run without, and a time zone that is not IANA. An empty
// label or time zone is allowed: it clears the value.
func validateTriggerStrings(config autopilotTriggerModel, diags *diag.Diagnostics) {
	if isKnown(config.CronExpression) && strings.TrimSpace(config.CronExpression.ValueString()) == "" {
		diags.AddAttributeError(
			path.Root("cron_expression"),
			"Empty cron_expression",
			"The cron_expression must not be empty.",
		)
	}
	if isKnown(config.Timezone) && config.Timezone.ValueString() != "" {
		if _, err := time.LoadLocation(config.Timezone.ValueString()); err != nil {
			diags.AddAttributeError(
				path.Root("timezone"),
				"Invalid time zone",
				fmt.Sprintf("%q is not an IANA time zone, such as Europe/Madrid.", config.Timezone.ValueString()),
			)
		}
	}
}

// validateTriggerKind rejects an unknown kind, a schedule trigger without a
// cron expression, and one kind's attributes on the other.
func validateTriggerKind(config autopilotTriggerModel, diags *diag.Diagnostics) {
	if !isKnown(config.Kind) {
		return
	}
	var notAllowed []namedValue
	var other string
	switch client.AutopilotTriggerKind(config.Kind.ValueString()) {
	case client.AutopilotTriggerSchedule:
		if config.CronExpression.IsNull() {
			diags.AddAttributeError(
				path.Root("cron_expression"),
				"Missing cron expression",
				"A schedule trigger needs a cron_expression.",
			)
		}
		notAllowed = []namedValue{
			{"provider_name", config.ProviderName},
			{"event_filters", config.EventFilters},
			{"signing_secret_wo", config.SigningSecretWO},
		}
		other = string(client.AutopilotTriggerWebhook)
	case client.AutopilotTriggerWebhook:
		notAllowed = []namedValue{{"cron_expression", config.CronExpression}, {"timezone", config.Timezone}}
		other = string(client.AutopilotTriggerSchedule)
	default:
		// Unknown, or rejected by the kind validator.
		return
	}
	for _, field := range notAllowed {
		if !field.value.IsNull() {
			diags.AddAttributeError(
				path.Root(field.attribute),
				fmt.Sprintf("Attribute not allowed on a %s trigger", config.Kind.ValueString()),
				fmt.Sprintf("%s only applies to a %[2]s trigger. Remove it, or set kind = %[2]q.", field.attribute, other),
			)
		}
	}
}

// validateEventFilters rejects the event filters the server would refuse,
// and an empty actions list, which the server returns as unset.
func validateEventFilters(ctx context.Context, value types.List, diags *diag.Diagnostics) {
	if !isKnown(value) {
		return
	}
	var filters []eventFilterModel
	diags.Append(value.ElementsAs(ctx, &filters, false)...)
	for i, filter := range filters {
		at := path.Root("event_filters").AtListIndex(i)
		if isKnown(filter.Event) && strings.TrimSpace(filter.Event.ValueString()) == "" {
			diags.AddAttributeError(
				at.AtName("event"),
				"Empty event",
				"An event filter needs an event name.",
			)
		}
		if !isKnown(filter.Actions) {
			continue
		}
		var actions []types.String
		diags.Append(filter.Actions.ElementsAs(ctx, &actions, false)...)
		if len(actions) == 0 {
			diags.AddAttributeError(
				at.AtName("actions"),
				"Empty actions",
				"actions must not be empty. Leave it unset to accept every action.",
			)
		}
		for j, action := range actions {
			if isKnown(action) && strings.TrimSpace(action.ValueString()) == "" {
				diags.AddAttributeError(
					at.AtName("actions").AtListIndex(j),
					"Empty action",
					"An action must not be empty.",
				)
			}
		}
	}
}

func (r *autopilotTriggerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config autopilotTriggerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	// Write-only signing_secret_wo is only in config.
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	autopilotID := client.AutopilotID(plan.AutopilotID.ValueString())
	// An empty label or time zone means none, so it is not sent.
	request := client.CreateAutopilotTriggerRequest{
		Kind:           client.AutopilotTriggerKind(plan.Kind.ValueString()),
		CronExpression: plan.CronExpression.ValueStringPointer(),
		Timezone:       nonEmptyPointer(config.Timezone),
		Label:          nonEmptyPointer(config.Label),
	}
	if isKnown(plan.ProviderName) {
		request.Provider = (*client.WebhookProvider)(plan.ProviderName.ValueStringPointer())
	}
	if isKnown(plan.EventFilters) {
		filters, diags := eventFiltersToSend(ctx, plan.EventFilters)
		resp.Diagnostics.Append(diags...)
		request.EventFilters = filters
	}
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.client.Autopilots.CreateTrigger(ctx, autopilotID, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create autopilot trigger",
			fmt.Sprintf("Adding a %s trigger to autopilot %q failed: %s.", request.Kind, autopilotID, err),
		)
		return
	}

	// Until the secret is set, state records no version, so a failure
	// here sends it again on the next apply.
	wantSecretVersion := plan.SigningSecretWOVersion
	plan.SigningSecretWOVersion = types.Int64Null()
	resp.Diagnostics.Append(applyAutopilotTrigger(ctx, &plan, created)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, autopilotTriggerIdentityOf(plan))...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !config.SigningSecretWO.IsNull() {
		if err := r.client.Autopilots.SetTriggerSigningSecret(ctx, autopilotID, created.ID, config.SigningSecretWO.ValueString()); err != nil {
			resp.Diagnostics.AddError(
				"Unable to set the trigger's signing secret",
				fmt.Sprintf("Trigger %q was created, and setting its signing secret failed: %s. The next apply retries.", created.ID, err),
			)
			return
		}
		plan.SigningSecretWOVersion = wantSecretVersion
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		resp.Diagnostics.Append(resp.Identity.Set(ctx, autopilotTriggerIdentityOf(plan))...)
	}
	// The server creates every trigger enabled; it is disabled only when the
	// configuration says so.
	if resp.Diagnostics.HasError() || !isKnown(config.Enabled) || config.Enabled.ValueBool() {
		return
	}

	disabled, err := r.client.Autopilots.UpdateTrigger(ctx, autopilotID, created.ID, client.UpdateAutopilotTriggerRequest{Enabled: new(false)})
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to disable autopilot trigger",
			fmt.Sprintf("Trigger %q was created enabled, and disabling it failed: %s. The next apply retries.", created.ID, err),
		)
		return
	}
	resp.Diagnostics.Append(applyAutopilotTrigger(ctx, &plan, disabled)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, autopilotTriggerIdentityOf(plan))...)
}

func (r *autopilotTriggerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state autopilotTriggerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	autopilotID := client.AutopilotID(state.AutopilotID.ValueString())
	id := client.AutopilotTriggerID(state.ID.ValueString())
	// There is no endpoint for one trigger; it comes with its autopilot.
	triggers, err := r.client.Autopilots.ListTriggers(ctx, autopilotID)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read autopilot trigger",
			fmt.Sprintf("Reading the triggers of autopilot %q from Multica failed: %s. Check that the token can see the autopilot.", autopilotID, err),
		)
		return
	}
	index := slices.IndexFunc(triggers, func(found client.AutopilotTrigger) bool { return found.ID == id })
	if index < 0 {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(applyAutopilotTrigger(ctx, &state, &triggers[index])...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, autopilotTriggerIdentityOf(state))...)
}

func (r *autopilotTriggerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config autopilotTriggerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	autopilotID := client.AutopilotID(state.AutopilotID.ValueString())
	id := client.AutopilotTriggerID(state.ID.ValueString())
	// What the configuration leaves unset is not sent, so the server keeps
	// a value set in Multica. "" drops a label or time zone.
	request := client.UpdateAutopilotTriggerRequest{
		Enabled: config.Enabled.ValueBoolPointer(),
		Label:   config.Label.ValueStringPointer(),
	}
	switch client.AutopilotTriggerKind(state.Kind.ValueString()) {
	case client.AutopilotTriggerSchedule:
		request.CronExpression = plan.CronExpression.ValueStringPointer()
		request.Timezone = config.Timezone.ValueStringPointer()
	case client.AutopilotTriggerWebhook:
		// Unset filters are not managed, and sending them would drop
		// payload conditions the provider does not model.
		if !config.EventFilters.IsNull() {
			filters, diags := eventFiltersToSend(ctx, plan.EventFilters)
			resp.Diagnostics.Append(diags...)
			request.EventFilters = &filters
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}
	updated, err := r.client.Autopilots.UpdateTrigger(ctx, autopilotID, id, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to update autopilot trigger",
			fmt.Sprintf("Updating trigger %q of autopilot %q failed: %s.", id, autopilotID, err),
		)
		return
	}

	// Until the secret is sent, state keeps the old version, so a failure
	// here sends it again on the next apply.
	wantSecretVersion := plan.SigningSecretWOVersion
	plan.SigningSecretWOVersion = state.SigningSecretWOVersion
	resp.Diagnostics.Append(applyAutopilotTrigger(ctx, &plan, updated)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, autopilotTriggerIdentityOf(plan))...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The secret is sent again only when its version changes. Removing it
	// from config leaves the secret on the server.
	if wantSecretVersion.Equal(state.SigningSecretWOVersion) {
		return
	}
	if !config.SigningSecretWO.IsNull() {
		if err := r.client.Autopilots.SetTriggerSigningSecret(ctx, autopilotID, id, config.SigningSecretWO.ValueString()); err != nil {
			resp.Diagnostics.AddError(
				"Unable to set the trigger's signing secret",
				fmt.Sprintf("Setting the signing secret of trigger %q of autopilot %q failed: %s. The next apply retries.", id, autopilotID, err),
			)
			return
		}
	}
	plan.SigningSecretWOVersion = wantSecretVersion
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, autopilotTriggerIdentityOf(plan))...)
}

func (r *autopilotTriggerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state autopilotTriggerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	autopilotID := client.AutopilotID(state.AutopilotID.ValueString())
	id := client.AutopilotTriggerID(state.ID.ValueString())
	err := r.client.Autopilots.DeleteTrigger(ctx, autopilotID, id)
	// A trigger already gone is what Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to delete autopilot trigger",
			fmt.Sprintf("Deleting trigger %q of autopilot %q failed: %s.", id, autopilotID, err),
		)
	}
}

// ImportState takes either the identity or the ID <autopilot_id>/<id>.
func (r *autopilotTriggerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	var identity autopilotTriggerIdentity
	if req.ID != "" {
		autopilotID, id, ok := strings.Cut(req.ID, "/")
		if !ok || autopilotID == "" || id == "" {
			resp.Diagnostics.AddError(
				"Invalid import ID",
				fmt.Sprintf("The import ID %q is not <autopilot_id>/<id>.", req.ID),
			)
			return
		}
		identity = autopilotTriggerIdentity{AutopilotID: types.StringValue(autopilotID), ID: types.StringValue(id)}
	} else {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("autopilot_id"), identity.AutopilotID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), identity.ID)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
}

// applyAutopilotTrigger copies what the server returned into model.
func applyAutopilotTrigger(ctx context.Context, model *autopilotTriggerModel, found *client.AutopilotTrigger) diag.Diagnostics {
	model.ID = types.StringValue(string(found.ID))
	model.AutopilotID = types.StringValue(string(found.AutopilotID))
	model.Kind = types.StringValue(string(found.Kind))
	model.CronExpression = nonEmptyString(found.CronExpression)
	// A label or time zone the trigger does not have is stored as "", the
	// value that clears it, so a configuration holding "" plans no change.
	model.Timezone = types.StringValue(stringOrEmpty(found.Timezone))
	model.Label = types.StringValue(stringOrEmpty(found.Label))
	model.ProviderName = types.StringPointerValue((*string)(found.Provider))
	model.Enabled = types.BoolValue(found.Enabled)
	model.WebhookPath = types.StringPointerValue(found.WebhookPath)
	model.WebhookURL = types.StringPointerValue(found.WebhookURL)
	if found.Kind != client.AutopilotTriggerWebhook {
		model.EventFilters = types.ListNull(eventFilterType)
		return nil
	}
	var diags diag.Diagnostics
	model.EventFilters, diags = eventFiltersValue(ctx, found.EventFilters)
	return diags
}

// eventFiltersValue converts the server's event filters to event_filters.
func eventFiltersValue(ctx context.Context, found []client.WebhookEventFilter) (types.List, diag.Diagnostics) {
	filters := make([]eventFilterModel, 0, len(found))
	var diags diag.Diagnostics
	for _, filter := range found {
		actions := types.ListNull(types.StringType)
		if len(filter.Actions) > 0 {
			var actionDiags diag.Diagnostics
			actions, actionDiags = types.ListValueFrom(ctx, types.StringType, filter.Actions)
			diags.Append(actionDiags...)
		}
		filters = append(filters, eventFilterModel{Event: types.StringValue(filter.Event), Actions: actions})
	}
	value, listDiags := types.ListValueFrom(ctx, eventFilterType, filters)
	diags.Append(listDiags...)
	return value, diags
}

// eventFiltersToSend converts configured event filters for a request.
func eventFiltersToSend(ctx context.Context, value types.List) ([]client.WebhookEventFilter, diag.Diagnostics) {
	var models []eventFilterModel
	diags := value.ElementsAs(ctx, &models, false)
	// Empty, not nil: an update sends [] to remove every filter.
	filters := []client.WebhookEventFilter{}
	for _, model := range models {
		filter := client.WebhookEventFilter{Event: model.Event.ValueString()}
		diags.Append(model.Actions.ElementsAs(ctx, &filter.Actions, false)...)
		filters = append(filters, filter)
	}
	return filters, diags
}

// autopilotTriggerIdentityOf returns the identity of the trigger model names.
func autopilotTriggerIdentityOf(model autopilotTriggerModel) autopilotTriggerIdentity {
	return autopilotTriggerIdentity{AutopilotID: model.AutopilotID, ID: model.ID}
}

// listAutopilotTriggers is the lister of multica_autopilot_trigger.
func listAutopilotTriggers(ctx context.Context, c *client.Client) ([]listedObject, error) {
	autopilots, err := c.Autopilots.List(ctx)
	if err != nil {
		return nil, err
	}
	var objects []listedObject
	for _, autopilot := range autopilots {
		if autopilot.Status == client.AutopilotArchived {
			continue
		}
		triggers, err := c.Autopilots.ListTriggers(ctx, autopilot.ID)
		if err != nil {
			return nil, err
		}
		for _, found := range triggers {
			name := string(found.Kind)
			if found.Label != nil && *found.Label != "" {
				name = *found.Label
			}
			objects = append(objects, listedObject{
				identity:    autopilotTriggerIdentity{AutopilotID: types.StringValue(string(autopilot.ID)), ID: types.StringValue(string(found.ID))},
				displayName: autopilot.Title + " / " + name,
			})
		}
	}
	return objects, nil
}
