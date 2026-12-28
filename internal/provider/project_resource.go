package provider

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	wsclient "github.com/secretstartups/terraform-provider-workshop/internal/client"
)

var (
	_ resource.Resource                = &ProjectResource{}
	_ resource.ResourceWithImportState = &ProjectResource{}
)

func NewProjectResource() resource.Resource {
	return &ProjectResource{}
}

// ProjectResource manages a Workshop project (POST/GET/PATCH/DELETE
// /projects, projects.controller.ts in workshop-be).
type ProjectResource struct {
	client *wsclient.ClientWithResponses
}

type ProjectResourceModel struct {
	Id             types.String `tfsdk:"id"`
	Name           types.String `tfsdk:"name"`
	Description    types.String `tfsdk:"description"`
	OrganizationID types.String `tfsdk:"organization_id"`
	TeamID         types.String `tfsdk:"team_id"`
}

func (r *ProjectResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (r *ProjectResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A Workshop project: a group of environments and services within an organization.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Project ID.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Project name.",
			},
			"description": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Project description.",
			},
			"organization_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The organization this project belongs to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"team_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "The team this project is assigned to (must belong to the same organization).",
			},
		},
	}
}

func (r *ProjectResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *ProjectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data ProjectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	orgID, diags := parseUUID("organization_id", data.OrganizationID)
	resp.Diagnostics.Append(diags...)
	teamID, diags := parseOptionalUUID("team_id", data.TeamID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.ProjectsControllerCreateWithResponse(ctx, wsclient.CreateProjectDto{
		Name:           data.Name.ValueString(),
		Description:    optionalString(data.Description),
		OrganizationId: orgID,
		TeamId:         teamID,
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create project", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON201 == nil {
		resp.Diagnostics.AddError("Unable to create project", httpError("create project", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, projectModelFromAPI(*apiResp.JSON201))...)
}

func (r *ProjectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data ProjectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.ProjectsControllerFindOneWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read project", err.Error())
		return
	}
	if apiResp.StatusCode() == 404 {
		resp.State.RemoveResource(ctx)
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to read project", httpError("read project", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, projectModelFromAPI(*apiResp.JSON200))...)
}

func (r *ProjectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data ProjectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	teamID, diags := parseOptionalUUID("team_id", data.TeamID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.ProjectsControllerUpdateWithResponse(ctx, data.Id.ValueString(), wsclient.UpdateProjectDto{
		Name:        optionalString(data.Name),
		Description: optionalString(data.Description),
		TeamId:      teamID,
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to update project", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to update project", httpError("update project", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, projectModelFromAPI(*apiResp.JSON200))...)
}

func (r *ProjectResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data ProjectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.ProjectsControllerRemoveWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete project", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) && apiResp.StatusCode() != 404 {
		resp.Diagnostics.AddError("Unable to delete project", httpError("delete project", apiResp.HTTPResponse, apiResp.Body))
	}
}

func (r *ProjectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func projectModelFromAPI(p wsclient.Project) ProjectResourceModel {
	model := ProjectResourceModel{
		Id:             types.StringValue(p.Id),
		Name:           types.StringValue(p.Name),
		Description:    types.StringValue(p.Description),
		OrganizationID: types.StringValue(p.OrganizationId),
	}
	if p.TeamId != nil {
		model.TeamID = types.StringValue(*p.TeamId)
	} else {
		model.TeamID = types.StringNull()
	}
	return model
}

func parseUUID(attr string, v types.String) (uuid.UUID, diag.Diagnostics) {
	var diags diag.Diagnostics
	id, err := uuid.Parse(v.ValueString())
	if err != nil {
		diags.AddAttributeError(path.Root(attr), "Invalid UUID", fmt.Sprintf("%q is not a valid UUID: %s", v.ValueString(), err))
	}
	return id, diags
}

func parseOptionalUUID(attr string, v types.String) (*uuid.UUID, diag.Diagnostics) {
	if v.IsNull() || v.IsUnknown() {
		return nil, nil
	}
	id, diags := parseUUID(attr, v)
	if diags.HasError() {
		return nil, diags
	}
	return &id, diags
}
