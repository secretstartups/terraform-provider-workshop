package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	wsclient "github.com/secretstartups/terraform-provider-workshop/internal/client"
)

var (
	_ resource.Resource                = &ServiceVariableResource{}
	_ resource.ResourceWithImportState = &ServiceVariableResource{}
)

func NewServiceVariableResource() resource.Resource {
	return &ServiceVariableResource{}
}

// ServiceVariableResource manages one of a service's default environment
// variables (PUT/GET/DELETE /services/:id/variables/defaults/:name,
// service-variables.controller.ts). Scoped to defaults only — per-environment
// overrides, dependency/link-sourced variables and preview-only values are
// out of scope for this milestone.
type ServiceVariableResource struct {
	client *wsclient.ClientWithResponses
}

type ServiceVariableResourceModel struct {
	Id          types.String `tfsdk:"id"`
	ServiceID   types.String `tfsdk:"service_id"`
	Name        types.String `tfsdk:"name"`
	Value       types.String `tfsdk:"value"`
	Description types.String `tfsdk:"description"`
}

func (r *ServiceVariableResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_service_variable"
}

func (r *ServiceVariableResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "One of a Workshop service's default environment variables. Values are stored in Vault and may be revealed " +
			"by anyone with the Secret read permission — treat this resource's state like any other secret-bearing Terraform state.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`<service_id>/<name>`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"service_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The service this variable belongs to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Variable name.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"value": schema.StringAttribute{
				Required:            true,
				Sensitive:           true,
				MarkdownDescription: "Variable value.",
			},
			"description": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "What the variable is for. Write-only: the API has no way to read it back, so it is not refreshed.",
			},
		},
	}
}

func (r *ServiceVariableResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *ServiceVariableResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data ServiceVariableResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.ServiceVariablesControllerSetDefaultWithResponse(ctx, data.ServiceID.ValueString(), data.Name.ValueString(), wsclient.SetVariableDto{
		Value:       data.Value.ValueString(),
		Description: optionalString(data.Description),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to set service variable", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to set service variable", httpError("set service variable", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	data.Id = types.StringValue(variableID(data.ServiceID.ValueString(), data.Name.ValueString()))
	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}

func (r *ServiceVariableResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data ServiceVariableResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.ServiceVariablesControllerDefaultValueWithResponse(ctx, data.ServiceID.ValueString(), data.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read service variable", err.Error())
		return
	}
	if apiResp.StatusCode() == 404 {
		resp.State.RemoveResource(ctx)
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to read service variable", httpError("read service variable", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	// defaultValue only returns {name, value} — description is write-only
	// (SetVariableDto), so it is kept as-is from prior state rather than
	// overwritten with an empty value here.
	data.Id = types.StringValue(variableID(data.ServiceID.ValueString(), data.Name.ValueString()))
	data.Value = types.StringValue(apiResp.JSON200.Value)
	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}

func (r *ServiceVariableResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data ServiceVariableResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.ServiceVariablesControllerSetDefaultWithResponse(ctx, data.ServiceID.ValueString(), data.Name.ValueString(), wsclient.SetVariableDto{
		Value:       data.Value.ValueString(),
		Description: optionalString(data.Description),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to update service variable", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to update service variable", httpError("update service variable", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	data.Id = types.StringValue(variableID(data.ServiceID.ValueString(), data.Name.ValueString()))
	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}

func (r *ServiceVariableResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data ServiceVariableResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.ServiceVariablesControllerDeleteDefaultWithResponse(ctx, data.ServiceID.ValueString(), data.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete service variable", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) && apiResp.StatusCode() != 404 {
		resp.Diagnostics.AddError("Unable to delete service variable", httpError("delete service variable", apiResp.HTTPResponse, apiResp.Body))
	}
}

// ImportState takes "<service_id>/<name>".
func (r *ServiceVariableResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError(
			"Unexpected Import Identifier",
			fmt.Sprintf("Expected import identifier of the form <service_id>/<name>, got: %q", req.ID),
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("service_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), parts[1])...)
}

func variableID(serviceID, name string) string {
	return serviceID + "/" + name
}
