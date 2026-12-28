package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	wsclient "github.com/secretstartups/terraform-provider-workshop/internal/client"
)

var (
	_ resource.Resource                = &ServiceResource{}
	_ resource.ResourceWithImportState = &ServiceResource{}
)

func NewServiceResource() resource.Resource {
	return &ServiceResource{}
}

// ServiceResource manages a Workshop service (POST/GET/PATCH/DELETE
// /services, services.controller.ts in workshop-be).
//
// Scope: identity/source fields plus the port/healthCheckPath/resources
// deployment-config shorthand. `PATCH /services/:id` (this resource's
// Update()) now folds that shorthand into deploymentConfig the same way
// `POST /services` does (services.service.ts's update() shares create()'s
// buildBaseConfig() translation, merging onto the existing config instead of
// silently dropping the fields as it once did). Full deployment config
// (replicas, autoscaling, ingress, raw envVars) is still out of scope — the
// per-field config route PATCH /services/:id/config
// (ServicesControllerUpdateConfigWithResponse, a full DeploymentConfigDto
// replace) remains a reasonable candidate for a future
// workshop_service_config resource for that.
type ServiceResource struct {
	client *wsclient.ClientWithResponses
}

type ServiceResourceModel struct {
	Id                    types.String `tfsdk:"id"`
	Name                  types.String `tfsdk:"name"`
	Description           types.String `tfsdk:"description"`
	Type                  types.String `tfsdk:"type"`
	ProjectID             types.String `tfsdk:"project_id"`
	RepositoryURL         types.String `tfsdk:"repository_url"`
	RepositoryBranch      types.String `tfsdk:"repository_branch"`
	TemplateID            types.String `tfsdk:"template_id"`
	Port                  types.Int64  `tfsdk:"port"`
	HealthCheckPath       types.String `tfsdk:"health_check_path"`
	ResourceRequestCPU    types.String `tfsdk:"resource_request_cpu"`
	ResourceRequestMemory types.String `tfsdk:"resource_request_memory"`
	ResourceLimitCPU      types.String `tfsdk:"resource_limit_cpu"`
	ResourceLimitMemory   types.String `tfsdk:"resource_limit_memory"`
}

func (r *ServiceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_service"
}

func (r *ServiceResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A Workshop service: a deployable component (web app, API, worker, ...) backed by a Git repository, within a project. " +
			"`port`/`health_check_path`/`resources_*` are the deployment-config shorthand (a type-appropriate port and " +
			"default request/limit are assigned when left unset); full deployment config (replicas, autoscaling, ingress) " +
			"is not managed here — see `workshop_service_environment` for per-environment deployment-target bindings and " +
			"`workshop_service_variable` for environment variables.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Service ID.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Service name, unique within its project.",
			},
			"description": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Service description.",
			},
			"type": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Service type: one of `web`, `api`, `worker`, `database`, `cache`, `custom`.",
				Validators: []validator.String{
					stringvalidator.OneOf("web", "api", "worker", "database", "cache", "custom"),
				},
			},
			"project_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The project this service belongs to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"repository_url": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Git repository URL. Source-control owned: not patchable after creation (`common/scm-owned-fields.ts`).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"repository_branch": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Repository branch. Defaults to `main` if unset. Source-control owned: not patchable after creation.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"template_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Template ID the service was created from, if any.",
			},
			"port": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Port the application listens on. Defaults to a type-appropriate guess (`80` web, `8080` api/worker/custom, `5432` database, `6379` cache) when unset.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"health_check_path": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "HTTP path for liveness/readiness probes. No health check is configured when unset.",
			},
			"resource_request_cpu": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "CPU request, e.g. `100m`. Defaults to `100m` when no resource field is set. " +
					"Setting any one of the four `resource_*` fields sends the whole resources object, replacing that default — set them together.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"resource_request_memory": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Memory request, e.g. `128Mi`. Defaults to `128Mi` when no resource field is set.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"resource_limit_cpu": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "CPU limit, e.g. `500m`. Defaults to `500m` when no resource field is set.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"resource_limit_memory": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Memory limit, e.g. `512Mi`. Defaults to `512Mi` when no resource field is set.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *ServiceResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *ServiceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data ServiceResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID, diags := parseUUID("project_id", data.ProjectID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.ServicesControllerCreateWithResponse(ctx, wsclient.CreateServiceDto{
		Name:             data.Name.ValueString(),
		Description:      optionalString(data.Description),
		Type:             wsclient.CreateServiceDtoType(data.Type.ValueString()),
		ProjectId:        projectID,
		RepositoryUrl:    data.RepositoryURL.ValueString(),
		RepositoryBranch: optionalString(data.RepositoryBranch),
		TemplateId:       optionalString(data.TemplateID),
		Port:             optionalFloat32(data.Port),
		HealthCheckPath:  optionalString(data.HealthCheckPath),
		Resources: serviceResourcesDto(
			data.ResourceRequestCPU, data.ResourceRequestMemory,
			data.ResourceLimitCPU, data.ResourceLimitMemory,
		),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create service", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON201 == nil {
		resp.Diagnostics.AddError("Unable to create service", httpError("create service", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, serviceModelFromAPI(*apiResp.JSON201))...)
}

func (r *ServiceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data ServiceResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.ServicesControllerFindOneWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read service", err.Error())
		return
	}
	if apiResp.StatusCode() == 404 {
		resp.State.RemoveResource(ctx)
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to read service", httpError("read service", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, serviceModelFromAPI(*apiResp.JSON200))...)
}

func (r *ServiceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data ServiceResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	svcType := wsclient.UpdateServiceDtoType(data.Type.ValueString())
	apiResp, err := r.client.ServicesControllerUpdateWithResponse(ctx, data.Id.ValueString(), wsclient.UpdateServiceDto{
		Name:            optionalString(data.Name),
		Description:     optionalString(data.Description),
		Type:            &svcType,
		TemplateId:      optionalString(data.TemplateID),
		Port:            optionalFloat32(data.Port),
		HealthCheckPath: optionalString(data.HealthCheckPath),
		Resources: serviceResourcesDto(
			data.ResourceRequestCPU, data.ResourceRequestMemory,
			data.ResourceLimitCPU, data.ResourceLimitMemory,
		),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to update service", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to update service", httpError("update service", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, serviceModelFromAPI(*apiResp.JSON200))...)
}

func (r *ServiceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data ServiceResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.ServicesControllerRemoveWithResponse(ctx, data.Id.ValueString(), nil)
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete service", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) && apiResp.StatusCode() != 404 {
		resp.Diagnostics.AddError("Unable to delete service", httpError("delete service", apiResp.HTTPResponse, apiResp.Body))
	}
}

func (r *ServiceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func serviceModelFromAPI(s wsclient.Service) ServiceResourceModel {
	model := ServiceResourceModel{
		Id:               types.StringValue(s.Id),
		Name:             types.StringValue(s.Name),
		Description:      types.StringValue(s.Description),
		Type:             types.StringValue(string(s.Type)),
		ProjectID:        types.StringValue(s.ProjectId),
		RepositoryURL:    types.StringValue(s.RepositoryUrl),
		RepositoryBranch: types.StringValue(s.RepositoryBranch),
	}
	if s.TemplateId != "" {
		model.TemplateID = types.StringValue(s.TemplateId)
	} else {
		model.TemplateID = types.StringNull()
	}

	model.Port, model.HealthCheckPath,
		model.ResourceRequestCPU, model.ResourceRequestMemory,
		model.ResourceLimitCPU, model.ResourceLimitMemory = serviceConfigShorthandFromMap(s.DeploymentConfig)

	return model
}

// serviceConfigShorthandFromMap reads the port/healthCheckPath/resources shorthand
// back out of a Service's untyped deploymentConfig (jsonb, so the generated client
// types it as map[string]any rather than a Go struct).
func serviceConfigShorthandFromMap(cfg map[string]any) (
	port types.Int64,
	healthCheckPath types.String,
	reqCPU, reqMem, limCPU, limMem types.String,
) {
	port, healthCheckPath = types.Int64Null(), types.StringNull()
	reqCPU, reqMem, limCPU, limMem = types.StringNull(), types.StringNull(), types.StringNull(), types.StringNull()
	if cfg == nil {
		return
	}
	if p, ok := cfg["port"].(float64); ok {
		port = types.Int64Value(int64(p))
	}
	if hc, ok := cfg["healthCheck"].(map[string]any); ok {
		if p, ok := hc["path"].(string); ok {
			healthCheckPath = types.StringValue(p)
		}
	}
	if res, ok := cfg["resources"].(map[string]any); ok {
		if reqs, ok := res["requests"].(map[string]any); ok {
			if v, ok := reqs["cpu"].(string); ok {
				reqCPU = types.StringValue(v)
			}
			if v, ok := reqs["memory"].(string); ok {
				reqMem = types.StringValue(v)
			}
		}
		if lims, ok := res["limits"].(map[string]any); ok {
			if v, ok := lims["cpu"].(string); ok {
				limCPU = types.StringValue(v)
			}
			if v, ok := lims["memory"].(string); ok {
				limMem = types.StringValue(v)
			}
		}
	}
	return
}

// serviceResourcesDto builds the anonymous resources struct CreateServiceDto and
// UpdateServiceDto both declare inline (identical shape, oapi-codegen gives each DTO
// its own unnamed type) — nil when none of the four fields are set, so the backend's
// default (100m/128Mi request, 500m/512Mi limit) is left alone.
func serviceResourcesDto(reqCPU, reqMem, limCPU, limMem types.String) *struct {
	Limits struct {
		Cpu    *string `json:"cpu,omitempty"`
		Memory *string `json:"memory,omitempty"`
	} `json:"limits"`
	Requests struct {
		Cpu    *string `json:"cpu,omitempty"`
		Memory *string `json:"memory,omitempty"`
	} `json:"requests"`
} {
	if reqCPU.IsNull() && reqMem.IsNull() && limCPU.IsNull() && limMem.IsNull() {
		return nil
	}
	out := &struct {
		Limits struct {
			Cpu    *string `json:"cpu,omitempty"`
			Memory *string `json:"memory,omitempty"`
		} `json:"limits"`
		Requests struct {
			Cpu    *string `json:"cpu,omitempty"`
			Memory *string `json:"memory,omitempty"`
		} `json:"requests"`
	}{}
	out.Requests.Cpu = optionalString(reqCPU)
	out.Requests.Memory = optionalString(reqMem)
	out.Limits.Cpu = optionalString(limCPU)
	out.Limits.Memory = optionalString(limMem)
	return out
}
