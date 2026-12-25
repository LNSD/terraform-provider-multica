// Package datasources implements the Multica Terraform data sources, one
// file per data source.
package datasources

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// guestsNote is added to both data sources' descriptions.
const guestsNote = "Guests are not returned: the server only lists them to clients that declare they can show them, and the provider does not."

// providerClient returns the client the provider passed to a data source's
// Configure. It returns nil, with no error, before the provider itself is
// configured.
func providerClient(providerData any, diags *diag.Diagnostics) *client.Client {
	if providerData == nil {
		return nil
	}
	multicaClient, ok := providerData.(*client.Client)
	if !ok {
		diags.AddError(
			"Unexpected provider data",
			fmt.Sprintf("The data source expected a *client.Client and got %T. This is a bug in the provider; please report it.", providerData),
		)
		return nil
	}
	return multicaClient
}

// requireNonEmptyFilter reports an attribute error when a filter is set to
// "". Leaving the filter out is how a configuration asks for no filtering,
// so an empty value (often an unset variable) is a mistake that would
// otherwise silently match everything.
func requireNonEmptyFilter(value types.String, attribute string, diagnostics *diag.Diagnostics) {
	if value.IsNull() || value.IsUnknown() || value.ValueString() != "" {
		return
	}
	diagnostics.AddAttributeError(
		path.Root(attribute),
		"Empty "+attribute,
		"The "+attribute+" filter is set to an empty string. Set it to a value, or leave it out to match everything.",
	)
}

func newMemberModel(member client.Member) memberModel {
	return memberModel{
		ID:     stringOrNull(member.ID),
		UserID: stringOrNull(member.UserID),
		Email:  stringOrNull(member.Email),
		Name:   stringOrNull(member.Name),
		Role:   stringOrNull(member.Role),
	}
}

// memberAttributes is the schema of memberModel with every attribute
// computed: the elements of multica_workspace_members.members, and the base of
// multica_workspace_member.
func memberAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":      schema.StringAttribute{Description: "UUID of the membership in the workspace.", Computed: true},
		"user_id": schema.StringAttribute{Description: "UUID of the user. Pass it where a member is expected, for example `multica_project.lead_id`.", Computed: true},
		"email":   schema.StringAttribute{Description: "Email address of the member.", Computed: true},
		"name":    schema.StringAttribute{Description: "Display name of the member.", Computed: true},
		"role":    schema.StringAttribute{Description: "What the member may do in the workspace: `owner`, `admin` or `member`.", Computed: true},
	}
}

// runtimeAttributes is the schema of runtimeModel with every attribute
// computed: the elements of multica_runtimes.runtimes, and the base of
// multica_runtime.
func runtimeAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":               schema.StringAttribute{Description: "UUID of the runtime. Pass it to `multica_agent.runtime_id`.", Computed: true},
		"name":             schema.StringAttribute{Description: "Name of the runtime as Multica shows it.", Computed: true},
		"runtime_provider": schema.StringAttribute{Description: "Agent CLI behind the runtime, for example `claude` or `codex`.", Computed: true},
		"runtime_mode":     schema.StringAttribute{Description: "Where the runtime runs: `local` or `cloud`.", Computed: true},
		"status":           schema.StringAttribute{Description: "Whether the runtime is reachable: `online` or `offline`, when the data source was read.", Computed: true},
		"owner_id":         schema.StringAttribute{Description: "UUID of the member who owns the runtime. Null when the runtime has no owner.", Computed: true},
		"visibility":       schema.StringAttribute{Description: "Who may use the runtime: `private` (owner and members it is shared with) or `public` (every workspace member).", Computed: true},
		"daemon_id":        schema.StringAttribute{Description: "ID of the machine whose daemon registered the runtime. Pass it to `multica_runtime_profile.daemon_id`. Null for a cloud runtime.", Computed: true},
	}
}

func newRuntimeModel(runtime client.Runtime) runtimeModel {
	return runtimeModel{
		ID:              stringOrNull(runtime.ID),
		Name:            stringOrNull(runtime.DisplayName()),
		RuntimeProvider: stringOrNull(runtime.Provider),
		RuntimeMode:     stringOrNull(runtime.RuntimeMode),
		Status:          stringOrNull(runtime.Status),
		OwnerID:         stringPointerOrNull(runtime.OwnerID),
		Visibility:      stringOrNull(runtime.Visibility),
		DaemonID:        stringPointerOrNull(runtime.DaemonID),
	}
}

// lookup names what a singular data source looks for, for its error
// messages.
type lookup struct {
	// Attribute is the lookup attribute, for example "name".
	Attribute string
	// Kind names the object, for example "skill".
	Kind string
	// Plural is the plural of Kind, for example "skills". It is set
	// explicitly because English does not always add "s".
	Plural string
	// Value is the configured lookup value.
	Value string
	// Qualifier is a second condition of the lookup, for example
	// ` and runtime_provider "claude"`, or "" when there is none.
	Qualifier string
}

// renameFix tells the user how to make an ambiguous lookup match one object.
const renameFix = "Rename one of them in Multica so the lookup names exactly one."

// findOne returns the only item that matches. When none or several match it
// reports an error on the lookup attribute instead, so a lookup never picks
// one of several objects silently.
func findOne[T any](items []T, matches func(T) bool, key lookup, diagnostics *diag.Diagnostics) (T, bool) {
	var found []T
	for _, item := range items {
		if matches(item) {
			found = append(found, item)
		}
	}
	switch len(found) {
	case 1:
		return found[0], true
	case 0:
		noneFoundError(key, "", diagnostics)
	default:
		severalFoundError(key, len(found), renameFix, diagnostics)
	}
	var zero T
	return zero, false
}

// noneFoundError reports a lookup that matched nothing. The note, "" when
// there is none, names a case where Multica hides an object that exists.
func noneFoundError(key lookup, note string, diagnostics *diag.Diagnostics) {
	detail := fmt.Sprintf("No %s with %s %q%s is in the configured workspace. Check the exact value in Multica.", key.Kind, key.Attribute, key.Value, key.Qualifier)
	if note != "" {
		detail += " " + note
	}
	diagnostics.AddAttributeError(
		path.Root(key.Attribute),
		"No "+key.Kind+" found",
		detail,
	)
}

// severalFoundError reports a lookup that matched count objects, and the fix
// that makes it match one.
func severalFoundError(key lookup, count int, fix string, diagnostics *diag.Diagnostics) {
	diagnostics.AddAttributeError(
		path.Root(key.Attribute),
		"Several "+key.Plural+" found",
		fmt.Sprintf("%d %s have %s %q%s in the configured workspace. %s", count, key.Plural, key.Attribute, key.Value, key.Qualifier, fix),
	)
}

// listError reports a failed list call the same way in every data source.
func listError(kind string, err error, diagnostics *diag.Diagnostics) {
	diagnostics.AddError(
		"Unable to list "+kind,
		fmt.Sprintf("Listing %s from Multica failed: %s. Check that the token can access the workspace.", kind, err),
	)
}

// stringOrNull is how every data source reads a string from Multica: a
// value Multica does not hold, "", reads as null, so a configuration tests it
// with `!= null`, coalesce or try (rule tf-attrs, §7).
func stringOrNull[T ~string](value T) types.String {
	if value == "" {
		return types.StringNull()
	}
	return types.StringValue(string(value))
}

// stringPointerOrNull is stringOrNull for a value Multica sends as nil or "".
func stringPointerOrNull[T ~string](value *T) types.String {
	if value == nil {
		return types.StringNull()
	}
	return stringOrNull(*value)
}

// agentAttributes is the schema of agentModel with every attribute computed:
// the elements of multica_agents.agents, and the base of multica_agent.
func agentAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":          schema.StringAttribute{Description: "UUID of the agent.", Computed: true},
		"name":        schema.StringAttribute{Description: "Name of the agent, unique within the workspace.", Computed: true},
		"description": schema.StringAttribute{Description: "Short free-text summary. Null when unset.", Computed: true},
		"avatar_url":  schema.StringAttribute{Description: "URL of the agent's picture, or an `emoji:` marker. Null when the agent has no avatar. Sensitive because a URL to a private upload carries its download signature.", Computed: true, Sensitive: true},
		"runtime_id":  schema.StringAttribute{Description: "UUID of the runtime the agent runs on. Null when the agent has no runtime.", Computed: true},
		"model":       schema.StringAttribute{Description: "Model ID the runtime uses. Null means the runtime default.", Computed: true},
		"status":      schema.StringAttribute{Description: "Live state when the data source was read: `idle`, `working`, `blocked`, `error` or `offline`.", Computed: true},
		"owner_id":    schema.StringAttribute{Description: "UUID of the member who owns the agent. Null when the agent has no owner.", Computed: true},
	}
}

func newAgentModel(agent client.Agent) agentModel {
	return agentModel{
		ID:          stringOrNull(agent.ID),
		Name:        stringOrNull(agent.Name),
		Description: stringOrNull(agent.Description),
		AvatarURL:   stringPointerOrNull(agent.AvatarURL),
		RuntimeID:   stringOrNull(agent.RuntimeID),
		Model:       stringOrNull(agent.Model),
		Status:      stringOrNull(agent.Status),
		OwnerID:     stringPointerOrNull(agent.OwnerID),
	}
}

func newSkillModel(skill client.Skill) skillModel {
	return skillModel{
		Name:        stringOrNull(skill.Name),
		ID:          stringOrNull(skill.ID),
		Description: stringOrNull(skill.Description),
	}
}

// skillAttributes is the schema of skillModel with every attribute computed:
// the elements of multica_skills.skills, and the base of multica_skill.
func skillAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":          schema.StringAttribute{Description: "UUID of the skill. Pass it to `multica_agent.skill_ids`.", Computed: true},
		"name":        schema.StringAttribute{Description: "Name of the skill, unique within the workspace.", Computed: true},
		"description": schema.StringAttribute{Description: "Short free-text summary. Null when unset.", Computed: true},
	}
}

// deprecationMessage is the DeprecationMessage of a data source kept under its
// old name for one release.
func deprecationMessage(replacement, old string) string {
	return "Use " + replacement + " instead. " + old + " will be removed in a future release."
}

// deprecationNote leads the description of a deprecated data source, so its
// page in the docs says so too.
func deprecationNote(message string) string {
	if message == "" {
		return ""
	}
	return "**Deprecated.** " + message + " "
}
