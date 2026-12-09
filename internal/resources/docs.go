package resources

import (
	"context"
	"fmt"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// docTitleMaxLength is the longest doc title the server accepts, in
// characters.
const docTitleMaxLength = 300

var (
	_ resource.ResourceWithConfigure      = &docResource{}
	_ resource.ResourceWithImportState    = &docResource{}
	_ resource.ResourceWithIdentity       = &docResource{}
	_ resource.ResourceWithModifyPlan     = &docResource{}
	_ resource.ResourceWithValidateConfig = &docResource{}
)

// NewDocResource returns the multica_doc resource.
func NewDocResource() resource.Resource {
	return &docResource{}
}

// NewDocListResource returns the multica_doc list resource, which finds the
// workspace's objects for `terraform query`.
func NewDocListResource() list.ListResource {
	return newListResource(&docResource{}, listDocs)
}

// docResource manages one doc of the Multica knowledge base.
type docResource struct {
	client *client.Client
}

// docModel maps the multica_doc schema.
type docModel struct {
	ID       types.String `tfsdk:"id"`
	Title    types.String `tfsdk:"title"`
	Content  types.String `tfsdk:"content"`
	FolderID types.String `tfsdk:"folder_id"`
	Revision types.Int64  `tfsdk:"revision"`
}

func (r *docResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_doc"
}

func (r *docResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A doc in the Multica knowledge base. The configuration owns the doc: an edit made in the app " +
			"shows in the next plan as a change back to the configured content. When the content changed after the plan, " +
			"the apply fails instead of overwriting it, and the next plan shows the change. A title changed both in the " +
			"app and in the configuration between plan and apply takes the configured title on a server with live editing on. " +
			"Destroying the doc only removes it from Terraform state: Multica lets only people signed in to the app " +
			"delete docs, so the doc stays in the workspace.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "UUID of the doc. Also the import ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"title": schema.StringAttribute{
				Description: "Title, at most 300 characters.",
				Required:    true,
			},
			"content": schema.StringAttribute{
				Description: "Content as Markdown. To upload a Markdown file from disk, set it to `file(\"path/to/doc.md\")`; a change to the file shows in the next plan. Text people are typing in the app counts once they save it.",
				Required:    true,
			},
			"folder_id": schema.StringAttribute{
				Description: "UUID of the folder the doc is in. Changing it moves the doc; `\"\"` puts it at the top level." +
					" Left unset, Terraform does not manage it, so a move made in Multica is kept.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"revision": schema.Int64Attribute{
				Description: "The server's revision counter, increased by every saved change.",
				Computed:    true,
			},
		},
	}
}

func (r *docResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *docResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *docResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config docModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !isKnown(config.Title) {
		return
	}

	title := config.Title.ValueString()
	if hasSurroundingSpace(title) {
		resp.Diagnostics.AddAttributeError(
			path.Root("title"),
			"Invalid doc title",
			fmt.Sprintf("The title %q starts or ends with whitespace, which Multica removes. Remove it from the configuration.", title),
		)
	}
	if length := utf8.RuneCountInString(title); length > docTitleMaxLength {
		resp.Diagnostics.AddAttributeError(
			path.Root("title"),
			"Invalid doc title",
			fmt.Sprintf("The title is %d characters long. Multica accepts at most %d.", length, docTitleMaxLength),
		)
	}
}

// ModifyPlan keeps revision while title and content are unchanged: a move
// keeps the revision, so moving the doc does not plan it as known after apply.
func (r *docResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// A null state is a create, a null plan a destroy.
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var plan, state docModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !plan.Title.Equal(state.Title) || !plan.Content.Equal(state.Content) {
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("revision"), state.Revision)...)
}

func (r *docResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan docModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request := client.CreateDocRequest{
		Title:    plan.Title.ValueString(),
		Content:  plan.Content.ValueString(),
		FolderID: docFolderIDPointer(plan.FolderID),
	}
	doc, err := r.client.Docs.Create(ctx, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create doc",
			fmt.Sprintf("Creating doc %q in Multica failed: %s. Check that folder_id names a folder of the workspace.", request.Title, err),
		)
		return
	}

	applyDoc(&plan, &doc.DocSummary)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *docResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state docModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.DocID(state.ID.ValueString())
	doc, err := r.client.Docs.Get(ctx, id)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read doc",
			fmt.Sprintf("Reading doc %q from Multica failed: %s. Check that the token can access the workspace.", id, err),
		)
		return
	}

	if state.Content.IsNull() || doc.Revision != state.Revision.ValueInt64() {
		state.Content = types.StringValue(doc.Content)
	}
	applyDoc(&state, &doc.DocSummary)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *docResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state docModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.DocID(state.ID.ValueString())
	// Terraform plans an update only when title, content or folder_id
	// changed, so one of the writes below fills summary.
	var summary client.DocSummary
	// The revision the planned content belongs to.
	revision := state.Revision.ValueInt64()
	if !plan.Title.Equal(state.Title) || !plan.Content.Equal(state.Content) {
		request := client.UpdateDocRequest{BaseRevision: state.Revision.ValueInt64()}
		if !plan.Title.Equal(state.Title) {
			request.Title = plan.Title.ValueStringPointer()
		}
		if !plan.Content.Equal(state.Content) {
			request.Content = plan.Content.ValueStringPointer()
		}
		written, err := r.client.Docs.Update(ctx, id, request)
		if err != nil {
			resp.Diagnostics.AddError(
				"Unable to update doc",
				fmt.Sprintf("Updating doc %q in Multica failed: %s. A revision conflict means someone edited it after the plan; run the plan again to see their change.", id, err),
			)
			return
		}
		if written.Merged {
			// The write is done and kept the other edit; record what the
			// server holds, so the next plan shows the difference.
			plan.Content = types.StringValue(written.Content)
			applyDoc(&plan, &written.DocSummary)
			resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
			resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
			resp.Diagnostics.AddError(
				"Doc changed since the plan",
				fmt.Sprintf("The doc %q (%s) was edited in Multica after the plan, and Multica merged that edit with this change instead of overwriting it. Run the plan again to see the merged content.", written.Title, id),
			)
			return
		}
		summary = written.DocSummary
		revision = written.Revision
	}
	if !plan.FolderID.Equal(state.FolderID) {
		moved, err := r.client.Docs.Move(ctx, id, client.MoveDocRequest{FolderID: docFolderIDPointer(plan.FolderID)})
		if err != nil {
			// A title or content write that landed is recorded, in the
			// folder the doc is still in.
			if summary.ID != "" {
				applyDoc(&plan, &summary)
				resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
				resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
			}
			resp.Diagnostics.AddError(
				"Unable to move doc",
				fmt.Sprintf("Moving doc %q in Multica failed: %s. Check that folder_id names a folder of the workspace.", id, err),
			)
			return
		}
		summary = *moved
		// A move keeps the revision, so a newer one here is someone else's
		// edit. State keeps the revision of the content it holds, and the
		// next Read takes the edited content.
		summary.Revision = revision
	}

	applyDoc(&plan, &summary)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

// Delete only forgets the doc: Multica refuses to delete a doc for a
// personal access token, which is what the provider signs in with.
func (r *docResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state docModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.AddWarning(
		"Doc left in Multica",
		fmt.Sprintf("The doc %q (%s) is no longer managed by Terraform but still exists in Multica, because only people signed in to the app can delete docs. Delete it in the app if it is no longer needed.",
			state.Title.ValueString(), state.ID.ValueString()),
	)
}

func (r *docResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// applyDoc copies what the server returned into model, except the content.
//
// A server with live editing on rewrites Markdown it stores into its own
// form, for example without the final newline. The content Terraform wrote
// stays in state while the revision it wrote is current; Read takes the
// server's content once the revision moves.
func applyDoc(model *docModel, doc *client.DocSummary) {
	model.ID = types.StringValue(string(doc.ID))
	model.Title = types.StringValue(doc.Title)
	model.FolderID = types.StringValue(topLevelAsEmpty(doc.FolderID))
	model.Revision = types.Int64Value(doc.Revision)
}

// listDocs is the lister of multica_doc.
func listDocs(ctx context.Context, c *client.Client) ([]listedObject, error) {
	docs, err := c.Docs.List(ctx)
	if err != nil {
		return nil, err
	}
	objects := make([]listedObject, len(docs))
	for i, doc := range docs {
		objects[i] = idObject(string(doc.ID), doc.Title)
	}
	return objects, nil
}
