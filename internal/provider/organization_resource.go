package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	wsclient "github.com/secretstartups/terraform-provider-workshop/internal/client"
)

var (
	_ resource.Resource                = &OrganizationResource{}
	_ resource.ResourceWithImportState = &OrganizationResource{}
)

func NewOrganizationResource() resource.Resource {
	return &OrganizationResource{}
}

// OrganizationResource manages a Workshop organization (POST/GET/PATCH/DELETE
// /organizations, organizations.controller.ts in workshop-be).
type OrganizationResource struct {
	client *wsclient.ClientWithResponses
}

// OrganizationResourceModel mirrors the Organization fields a Terraform
// practitioner can set or needs to see; Organization carries many more
// relations (members, projects, clusters, ...) that belong to their own
// resources/data sources instead.
type OrganizationResourceModel struct {
	Id          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Size        types.String `tfsdk:"size"`
	Website     types.String `tfsdk:"website"`
}

func (r *OrganizationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization"
}

func (r *OrganizationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A Workshop organization: the top-level tenant that owns projects, teams, clusters and domains.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Organization ID.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Organization name.",
			},
			"description": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Organization description.",
			},
			"size": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Free-text company size, as shown in the Workshop UI.",
			},
			"website": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Organization website URL.",
			},
		},
	}
}

func (r *OrganizationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *OrganizationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data OrganizationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.OrganizationsControllerCreateWithResponse(ctx, wsclient.CreateOrganizationDto{
		Name:        data.Name.ValueString(),
		Description: optionalString(data.Description),
		Size:        optionalString(data.Size),
		Website:     optionalString(data.Website),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create organization", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON201 == nil {
		resp.Diagnostics.AddError("Unable to create organization", httpError("create organization", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, organizationModelFromAPI(*apiResp.JSON201))...)
}

func (r *OrganizationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data OrganizationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.OrganizationsControllerFindOneWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read organization", err.Error())
		return
	}
	if apiResp.StatusCode() == 404 {
		resp.State.RemoveResource(ctx)
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to read organization", httpError("read organization", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, organizationModelFromAPI(*apiResp.JSON200))...)
}

func (r *OrganizationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data OrganizationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateResp, err := r.client.OrganizationsControllerUpdateWithResponse(ctx, data.Id.ValueString(), wsclient.UpdateOrganizationDto{
		Name:        optionalString(data.Name),
		Description: optionalString(data.Description),
		Size:        optionalString(data.Size),
		Website:     optionalString(data.Website),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to update organization", err.Error())
		return
	}
	if !isSuccess(updateResp.StatusCode()) {
		resp.Diagnostics.AddError("Unable to update organization", httpError("update organization", updateResp.HTTPResponse, updateResp.Body))
		return
	}

	// PATCH /organizations/:id returns TypeORM's UpdateResult, not the
	// updated entity (organizations.service.ts's update() returns
	// this.orgRepo.update(...) directly) — read the organization back to get
	// authoritative state.
	readResp, err := r.client.OrganizationsControllerFindOneWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read organization after update", err.Error())
		return
	}
	if !isSuccess(readResp.StatusCode()) || readResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to read organization after update", httpError("read organization", readResp.HTTPResponse, readResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, organizationModelFromAPI(*readResp.JSON200))...)
}

func (r *OrganizationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data OrganizationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.OrganizationsControllerRemoveWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete organization", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) && apiResp.StatusCode() != 404 {
		resp.Diagnostics.AddError("Unable to delete organization", httpError("delete organization", apiResp.HTTPResponse, apiResp.Body))
	}
}

func (r *OrganizationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func organizationModelFromAPI(org wsclient.Organization) OrganizationResourceModel {
	return OrganizationResourceModel{
		Id:          types.StringValue(org.Id),
		Name:        types.StringValue(org.Name),
		Description: stringValue(org.Description),
		Size:        stringValue(org.Size),
		Website:     stringValue(org.Website),
	}
}
