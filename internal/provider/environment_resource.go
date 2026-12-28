package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	wsclient "github.com/secretstartups/terraform-provider-workshop/internal/client"
)

var (
	_ resource.Resource                = &EnvironmentResource{}
	_ resource.ResourceWithImportState = &EnvironmentResource{}
)

func NewEnvironmentResource() resource.Resource {
	return &EnvironmentResource{}
}

// EnvironmentResource manages a Workshop environment (POST/GET/PATCH/DELETE
// /environments, environments.controller.ts in workshop-be).
type EnvironmentResource struct {
	client *wsclient.ClientWithResponses
}

type EnvironmentResourceModel struct {
	Id               types.String `tfsdk:"id"`
	Name             types.String `tfsdk:"name"`
	Description      types.String `tfsdk:"description"`
	ProjectID        types.String `tfsdk:"project_id"`
	Type             types.String `tfsdk:"type"`
	InfrastructureID types.String `tfsdk:"infrastructure_id"`
}

func (r *EnvironmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_environment"
}

func (r *EnvironmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A Workshop environment: where a project's services are deployed (development, staging, production, or a custom environment).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Environment ID.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Environment name.",
			},
			"description": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Environment description.",
			},
			"project_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The project this environment belongs to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"type": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Environment type: one of `development`, `staging`, `production`, `custom`.",
				Validators: []validator.String{
					stringvalidator.OneOf("development", "staging", "production", "custom"),
				},
			},
			"infrastructure_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "The cluster/infrastructure this environment deploys to.",
			},
		},
	}
}

func (r *EnvironmentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *EnvironmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data EnvironmentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID, diags := parseUUID("project_id", data.ProjectID)
	resp.Diagnostics.Append(diags...)
	infraID, diags := parseOptionalUUID("infrastructure_id", data.InfrastructureID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.EnvironmentsControllerCreateWithResponse(ctx, wsclient.CreateEnvironmentDto{
		Name:             data.Name.ValueString(),
		Description:      optionalString(data.Description),
		ProjectId:        projectID,
		Type:             wsclient.CreateEnvironmentDtoType(data.Type.ValueString()),
		InfrastructureId: infraID,
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create environment", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON201 == nil {
		resp.Diagnostics.AddError("Unable to create environment", httpError("create environment", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, environmentModelFromAPI(*apiResp.JSON201))...)
}

func (r *EnvironmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data EnvironmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.EnvironmentsControllerFindOneWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read environment", err.Error())
		return
	}
	if apiResp.StatusCode() == 404 {
		resp.State.RemoveResource(ctx)
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to read environment", httpError("read environment", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, environmentModelFromAPI(*apiResp.JSON200))...)
}

func (r *EnvironmentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data EnvironmentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	infraID, diags := parseOptionalUUID("infrastructure_id", data.InfrastructureID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	envType := wsclient.UpdateEnvironmentDtoType(data.Type.ValueString())
	apiResp, err := r.client.EnvironmentsControllerUpdateWithResponse(ctx, data.Id.ValueString(), wsclient.UpdateEnvironmentDto{
		Name:             optionalString(data.Name),
		Description:      optionalString(data.Description),
		Type:             &envType,
		InfrastructureId: infraID,
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to update environment", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to update environment", httpError("update environment", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, environmentModelFromAPI(*apiResp.JSON200))...)
}

func (r *EnvironmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data EnvironmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.EnvironmentsControllerRemoveWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete environment", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) && apiResp.StatusCode() != 404 {
		resp.Diagnostics.AddError("Unable to delete environment", httpError("delete environment", apiResp.HTTPResponse, apiResp.Body))
	}
}

func (r *EnvironmentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func environmentModelFromAPI(e wsclient.Environment) EnvironmentResourceModel {
	model := EnvironmentResourceModel{
		Id:          types.StringValue(e.Id),
		Name:        types.StringValue(e.Name),
		Description: types.StringValue(e.Description),
		ProjectID:   types.StringValue(e.ProjectId),
		Type:        types.StringValue(string(e.Type)),
	}
	if e.InfrastructureId != "" {
		model.InfrastructureID = types.StringValue(e.InfrastructureId)
	} else {
		model.InfrastructureID = types.StringNull()
	}
	return model
}
