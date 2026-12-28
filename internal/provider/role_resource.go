package provider

import (
	"context"
	"fmt"
	"strings"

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
	_ resource.Resource                = &RoleResource{}
	_ resource.ResourceWithImportState = &RoleResource{}
)

func NewRoleResource() resource.Resource {
	return &RoleResource{}
}

// RoleResource manages a Workshop custom role (POST/GET/PATCH/DELETE
// organizations/:organizationId/roles[/:roleId], roles.controller.ts).
//
// This is a full CRUD resource, not a read-only data source: despite the
// `Role` entity having an `isSystemRole` column, every code path that creates
// a role (roles.service.ts's create(), createDefaultRoles() which seeds an
// org's initial 5 templates, and duplicate()) hardcodes `isSystemRole:
// false`, and nothing in the application ever sets it true — so, in
// practice, every row the API lets you fetch is an equally mutable/deletable
// custom role, including the seeded "defaults". The real fixed roles
// (`SystemRole.OWNER`/`SystemRole.ADMIN`) are a separate enum column on org
// and team membership rows, not reachable through this controller at all —
// out of scope here; see the provider README's Open Items.
//
// GET .../roles/templates (a static, unparameterized catalog with no
// per-org identity) is deliberately not modeled as a resource or data
// source — see the resource's MarkdownDescription.
type RoleResource struct {
	client *wsclient.ClientWithResponses
}

type RoleResourceModel struct {
	Id             types.String `tfsdk:"id"`
	OrganizationID types.String `tfsdk:"organization_id"`
	Name           types.String `tfsdk:"name"`
	Description    types.String `tfsdk:"description"`
	Permissions    types.List   `tfsdk:"permissions"`
	IsSystemRole   types.Bool   `tfsdk:"is_system_role"`
	MemberCount    types.Int64  `tfsdk:"member_count"`
	CreatedBy      types.String `tfsdk:"created_by"`
}

func (r *RoleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_role"
}

func (r *RoleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A custom Workshop role within an organization: a named set of permission strings that can be bound to " +
			"organization members or team members. See `GET /organizations/{organizationId}/permissions/metadata` (not modeled here) for " +
			"the full catalog of valid permission strings. Does not manage the fixed `owner`/`admin` system roles, which are not exposed " +
			"through this API at all (set directly on membership rows) — see the provider README's Open Items.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Role ID.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The organization this role belongs to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Role name, unique within the organization.",
			},
			"description": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Role description.",
			},
			"permissions": schema.ListAttribute{
				ElementType:         types.StringType,
				Required:            true,
				MarkdownDescription: "Permission strings granted by this role, e.g. `[\"projects.create\", \"infrastructure.manage\"]`.",
			},
			"is_system_role": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Always `false` for any role reachable through this API — see the resource description.",
			},
			"member_count": schema.Int64Attribute{
				Computed:            true,
				MarkdownDescription: "Number of organization members and team members currently assigned this role.",
			},
			"created_by": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "ID of the user who created the role, if known.",
			},
		},
	}
}

func (r *RoleResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *RoleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data RoleResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var permissions []string
	resp.Diagnostics.Append(data.Permissions.ElementsAs(ctx, &permissions, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.RolesControllerCreateWithResponse(ctx, data.OrganizationID.ValueString(), wsclient.CreateRoleDto{
		Name:        data.Name.ValueString(),
		Description: optionalString(data.Description),
		Permissions: permissions,
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create role", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON201 == nil {
		resp.Diagnostics.AddError("Unable to create role", httpError("create role", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	model, diags := roleModelFromAPI(ctx, *apiResp.JSON201)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *RoleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data RoleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.RolesControllerFindOneWithResponse(ctx, data.OrganizationID.ValueString(), data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read role", err.Error())
		return
	}
	if apiResp.StatusCode() == 404 {
		resp.State.RemoveResource(ctx)
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to read role", httpError("read role", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	model, diags := roleModelFromAPI(ctx, *apiResp.JSON200)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *RoleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data RoleResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var permissions []string
	resp.Diagnostics.Append(data.Permissions.ElementsAs(ctx, &permissions, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.RolesControllerUpdateWithResponse(ctx, data.OrganizationID.ValueString(), data.Id.ValueString(), wsclient.UpdateRoleDto{
		Name:        optionalString(data.Name),
		Description: optionalString(data.Description),
		Permissions: &permissions,
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to update role", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to update role", httpError("update role", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	model, diags := roleModelFromAPI(ctx, *apiResp.JSON200)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *RoleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data RoleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.RolesControllerRemoveWithResponse(ctx, data.OrganizationID.ValueString(), data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete role", err.Error())
		return
	}
	// A role still assigned to a member (RoleUsageDto.canDelete == false) is
	// refused with a 4xx — surfaced here like any other API error, not
	// silently ignored, since Terraform destroy should fail loudly rather
	// than leave the role orphaned in state.
	if !isSuccess(apiResp.StatusCode()) && apiResp.StatusCode() != 404 {
		resp.Diagnostics.AddError("Unable to delete role", httpError("delete role", apiResp.HTTPResponse, apiResp.Body))
	}
}

// ImportState takes "<organization_id>/<id>".
func (r *RoleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError(
			"Unexpected Import Identifier",
			fmt.Sprintf("Expected import identifier of the form <organization_id>/<id>, got: %q", req.ID),
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

func roleModelFromAPI(ctx context.Context, role wsclient.RoleResponseDto) (RoleResourceModel, diag.Diagnostics) {
	model := RoleResourceModel{
		Id:             types.StringValue(role.Id),
		OrganizationID: types.StringValue(role.OrganizationId),
		Name:           types.StringValue(role.Name),
		Description:    stringValue(role.Description),
		IsSystemRole:   types.BoolValue(role.IsSystemRole),
		CreatedBy:      stringValue(role.CreatedBy),
	}
	if role.MemberCount != nil {
		model.MemberCount = types.Int64Value(int64(*role.MemberCount))
	} else {
		model.MemberCount = types.Int64Null()
	}

	permissions, diags := types.ListValueFrom(ctx, types.StringType, role.Permissions)
	model.Permissions = permissions
	return model, diags
}
