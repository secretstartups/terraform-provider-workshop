package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	wsclient "github.com/secretstartups/terraform-provider-workshop/internal/client"
)

var (
	_ resource.Resource                = &ApiTokenResource{}
	_ resource.ResourceWithImportState = &ApiTokenResource{}
)

func NewApiTokenResource() resource.Resource {
	return &ApiTokenResource{}
}

// ApiTokenResource manages a personal Workshop API token
// (POST/GET/DELETE users/me/api-tokens, api-tokens.controller.ts). Unlike
// every other resource in this provider, tokens are not organization-scoped
// — they belong to whichever user's api_token the provider itself
// authenticates with (workshop-be proxies to an external IAM microservice
// that has no notion of organization at all here).
//
// Tokens are create/delete only: there is no PATCH route, so every attribute
// is RequiresReplace. The raw secret value is returned exactly once, on
// create (`CreateApiTokenResponseDto.secret`) — no GET route, including the
// list this resource's Read() uses (there is no single-token GET either),
// ever returns it again. Read() therefore carries the secret forward from
// prior state rather than refreshing it (the same "write-only, can't read
// back" shape as workshop_service_variable's description), and
// `terraform import` can never populate it — the imported resource's
// `secret` stays null until the next full re-create.
type ApiTokenResource struct {
	client *wsclient.ClientWithResponses
}

type ApiTokenResourceModel struct {
	Id            types.String `tfsdk:"id"`
	Name          types.String `tfsdk:"name"`
	Description   types.String `tfsdk:"description"`
	Scopes        types.List   `tfsdk:"scopes"`
	ExpiresInDays types.Int64  `tfsdk:"expires_in_days"`
	Secret        types.String `tfsdk:"secret"`
	Prefix        types.String `tfsdk:"prefix"`
	CreatedAt     types.String `tfsdk:"created_at"`
	LastUsedAt    types.String `tfsdk:"last_used_at"`
	ExpiresAt     types.String `tfsdk:"expires_at"`
}

func (r *ApiTokenResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_api_token"
}

func (r *ApiTokenResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A personal Workshop API token. Scoped to whichever user the provider's own `api_token` authenticates as — " +
			"not to an organization. Immutable after creation (create/delete only, no update); every attribute forces replacement. " +
			"⚠️ The `secret` value is shown only once, in the create response — it cannot be read back from the API afterwards, so " +
			"`terraform import` can never recover it (the imported resource's `secret` stays null until the next full re-create).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Token ID.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Token name.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"description": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "What the token is for.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"scopes": schema.ListAttribute{
				ElementType:         types.StringType,
				Required:            true,
				MarkdownDescription: "Permission scopes granted to the token, e.g. `[\"projects.view\", \"services.view\"]`. See `GET /users/me/api-tokens/scopes` for the available list.",
				PlanModifiers:       []planmodifier.List{listplanmodifier.RequiresReplace()},
			},
			"expires_in_days": schema.Int64Attribute{
				Required:            true,
				MarkdownDescription: "Days until the token expires, 1-90.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"secret": schema.StringAttribute{
				Computed:            true,
				Sensitive:           true,
				MarkdownDescription: "⚠️ The full token value. Known only right after `terraform apply` creates it — never refreshed afterwards, and never recoverable by `terraform import`.",
			},
			"prefix": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "First 8 characters of the token, safe to display.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "When the token was created.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"last_used_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "When the token was last used, if ever.",
			},
			"expires_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "When the token expires.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *ApiTokenResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*wsclient.ClientWithResponses)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *client.ClientWithResponses, got: %T", req.ProviderData))
		return
	}
	r.client = client
}

func (r *ApiTokenResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data ApiTokenResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var scopes []string
	resp.Diagnostics.Append(data.Scopes.ElementsAs(ctx, &scopes, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.ApiTokensControllerCreateTokenWithResponse(ctx, wsclient.CreateApiTokenDto{
		Name:          data.Name.ValueString(),
		Description:   optionalString(data.Description),
		Scopes:        scopes,
		ExpiresInDays: float32(data.ExpiresInDays.ValueInt64()),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create API token", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON201 == nil {
		resp.Diagnostics.AddError("Unable to create API token", httpError("create API token", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	model, diags := apiTokenModelFromCreate(ctx, data, *apiResp.JSON201)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *ApiTokenResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data ApiTokenResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.ApiTokensControllerListTokensWithResponse(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read API token", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to read API token", httpError("read API token", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	var found *wsclient.ApiTokenResponseDto
	for i, tok := range *apiResp.JSON200 {
		if tok.Id == data.Id.ValueString() {
			found = &(*apiResp.JSON200)[i]
			break
		}
	}
	if found == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	model, diags := apiTokenModelFromList(ctx, data, *found)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

// Update is never reached in practice — every attribute is RequiresReplace —
// but is implemented defensively in case Terraform core ever calls it.
func (r *ApiTokenResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data ApiTokenResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}

func (r *ApiTokenResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data ApiTokenResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.ApiTokensControllerRevokeTokenWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete API token", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) && apiResp.StatusCode() != 404 {
		resp.Diagnostics.AddError("Unable to delete API token", httpError("delete API token", apiResp.HTTPResponse, apiResp.Body))
	}
}

// ImportState takes the token id. secret and expires_in_days cannot be
// recovered (see the resource's doc comment) and stay null/unknown.
func (r *ApiTokenResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// apiTokenModelFromCreate populates state right after Create(), where the
// secret and the full ApiTokenResponseDto are both available.
func apiTokenModelFromCreate(ctx context.Context, plan ApiTokenResourceModel, created wsclient.CreateApiTokenResponseDto) (ApiTokenResourceModel, diag.Diagnostics) {
	model := plan
	model.Secret = types.StringValue(created.Secret)
	return apiTokenModelFromList(ctx, model, created.Token)
}

// apiTokenModelFromList refreshes everything ApiTokensControllerListTokens
// can tell us; secret and expires_in_days are preserved from the prior state
// since the API never returns them again after creation.
func apiTokenModelFromList(ctx context.Context, prior ApiTokenResourceModel, tok wsclient.ApiTokenResponseDto) (ApiTokenResourceModel, diag.Diagnostics) {
	model := prior
	model.Id = types.StringValue(tok.Id)
	model.Name = types.StringValue(tok.Name)
	model.Prefix = types.StringValue(tok.Prefix)
	model.CreatedAt = types.StringValue(tok.CreatedAt)
	model.LastUsedAt = stringValue(tok.LastUsedAt)
	model.ExpiresAt = stringValue(tok.ExpiresAt)

	scopes, diags := types.ListValueFrom(ctx, types.StringType, tok.Scopes)
	model.Scopes = scopes
	return model, diags
}
