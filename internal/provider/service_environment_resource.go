package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	wsclient "github.com/secretstartups/terraform-provider-workshop/internal/client"
)

var (
	_ resource.Resource                = &ServiceEnvironmentResource{}
	_ resource.ResourceWithImportState = &ServiceEnvironmentResource{}
)

func NewServiceEnvironmentResource() resource.Resource {
	return &ServiceEnvironmentResource{}
}

// ServiceEnvironmentResource manages a service's deployment-target binding
// to an environment (POST/PATCH/DELETE /services/:id/environments[/:environmentId],
// services.controller.ts). It does not deploy the service — it only
// registers the environment as a target, matching the API's own scope.
//
// Per-environment deployment config override (AttachEnvironmentDto's
// deploymentConfig) is left out for the same reason noted on
// ServiceResource: it is a full DeploymentConfigDto, better modeled by a
// future dedicated resource than bolted on here.
type ServiceEnvironmentResource struct {
	client *wsclient.ClientWithResponses
}

type ServiceEnvironmentResourceModel struct {
	Id               types.String `tfsdk:"id"`
	ServiceID        types.String `tfsdk:"service_id"`
	EnvironmentID    types.String `tfsdk:"environment_id"`
	AutoDeployOnPush types.Bool   `tfsdk:"auto_deploy_on_push"`
	AutoDeployBranch types.String `tfsdk:"auto_deploy_branch"`
}

func (r *ServiceEnvironmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_service_environment"
}

func (r *ServiceEnvironmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Attaches a Workshop service to an environment (deployment target). Does not deploy the service.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Binding ID.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"service_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The service to attach.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"environment_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The environment (deployment target) to attach it to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"auto_deploy_on_push": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Auto-deploy to this environment when CI pushes a new image. Defaults to `false`.",
			},
			"auto_deploy_branch": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "The branch whose builds auto-deploy here (e.g. `main` for production); unset: the service's own branch.",
			},
		},
	}
}

func (r *ServiceEnvironmentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *ServiceEnvironmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data ServiceEnvironmentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	environmentID, diags := parseUUID("environment_id", data.EnvironmentID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.ServicesControllerAttachEnvironmentWithResponse(ctx, data.ServiceID.ValueString(), wsclient.AttachEnvironmentDto{
		EnvironmentId:    environmentID,
		AutoDeployOnPush: data.AutoDeployOnPush.ValueBoolPointer(),
		AutoDeployBranch: optionalString(data.AutoDeployBranch),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to attach service to environment", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON201 == nil {
		resp.Diagnostics.AddError("Unable to attach service to environment", httpError("attach service to environment", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, serviceEnvironmentModelFromAPI(*apiResp.JSON201))...)
}

func (r *ServiceEnvironmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data ServiceEnvironmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	binding, diags := r.findBinding(ctx, data.ServiceID.ValueString(), data.EnvironmentID.ValueString())
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if binding == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, serviceEnvironmentModelFromAPI(*binding))...)
}

func (r *ServiceEnvironmentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data ServiceEnvironmentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.ServicesControllerUpdateEnvironmentWithResponse(ctx, data.ServiceID.ValueString(), data.EnvironmentID.ValueString(), wsclient.UpdateEnvironmentBindingDto{
		AutoDeployOnPush: data.AutoDeployOnPush.ValueBoolPointer(),
		AutoDeployBranch: optionalString(data.AutoDeployBranch),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to update service environment binding", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to update service environment binding", httpError("update service environment binding", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, serviceEnvironmentModelFromAPI(*apiResp.JSON200))...)
}

func (r *ServiceEnvironmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data ServiceEnvironmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.ServicesControllerDetachEnvironmentWithResponse(ctx, data.ServiceID.ValueString(), data.EnvironmentID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to detach service from environment", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) && apiResp.StatusCode() != 404 {
		resp.Diagnostics.AddError("Unable to detach service from environment", httpError("detach service from environment", apiResp.HTTPResponse, apiResp.Body))
	}
}

// ImportState takes "<service_id>/<environment_id>" — there is no single-binding
// GET endpoint, so Read (via ServicesControllerListEnvironments) looks the binding
// up from both halves afterwards.
func (r *ServiceEnvironmentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError(
			"Unexpected Import Identifier",
			fmt.Sprintf("Expected import identifier of the form <service_id>/<environment_id>, got: %q", req.ID),
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("service_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("environment_id"), parts[1])...)
}

func (r *ServiceEnvironmentResource) findBinding(ctx context.Context, serviceID, environmentID string) (*wsclient.ServiceEnvironment, diag.Diagnostics) {
	var diags diag.Diagnostics

	apiResp, err := r.client.ServicesControllerListEnvironmentsWithResponse(ctx, serviceID)
	if err != nil {
		diags.AddError("Unable to list service environments", err.Error())
		return nil, diags
	}
	if apiResp.StatusCode() == 404 {
		return nil, diags
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		diags.AddError("Unable to list service environments", httpError("list service environments", apiResp.HTTPResponse, apiResp.Body))
		return nil, diags
	}

	for _, binding := range *apiResp.JSON200 {
		if binding.EnvironmentId == environmentID {
			b := binding
			return &b, diags
		}
	}
	return nil, diags
}

func serviceEnvironmentModelFromAPI(b wsclient.ServiceEnvironment) ServiceEnvironmentResourceModel {
	model := ServiceEnvironmentResourceModel{
		Id:               types.StringValue(b.Id),
		ServiceID:        types.StringValue(b.ServiceId),
		EnvironmentID:    types.StringValue(b.EnvironmentId),
		AutoDeployOnPush: types.BoolValue(b.AutoDeployOnPush),
	}
	if b.AutoDeployBranch != nil {
		model.AutoDeployBranch = types.StringValue(*b.AutoDeployBranch)
	} else {
		model.AutoDeployBranch = types.StringNull()
	}
	return model
}
