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
	_ resource.Resource                = &TeamMemberResource{}
	_ resource.ResourceWithImportState = &TeamMemberResource{}
)

func NewTeamMemberResource() resource.Resource {
	return &TeamMemberResource{}
}

// TeamMemberResource manages one team membership binding — an existing
// organization member added directly to a team (POST
// teams/:organizationId/:teamId/members, teams.controller.ts's addMember).
//
// The email-invite flow (POST .../members/invite, a TeamInvitation that only
// becomes a TeamMember once accepted) is a materially different, asynchronous
// flow and is out of scope here — this resource only manages direct bindings
// of users already in the organization, identified by user_id.
//
// There is no single-binding GET — only GET .../members (list-all) — so
// Read() lists and scans for the binding's id, the same pattern
// workshop_service_environment uses for the same reason.
type TeamMemberResource struct {
	client *wsclient.ClientWithResponses
}

type TeamMemberResourceModel struct {
	Id              types.String `tfsdk:"id"`
	OrganizationID  types.String `tfsdk:"organization_id"`
	TeamID          types.String `tfsdk:"team_id"`
	UserID          types.String `tfsdk:"user_id"`
	RoleID          types.String `tfsdk:"role_id"`
	InheritsOrgRole types.Bool   `tfsdk:"inherits_org_role"`
	Status          types.String `tfsdk:"status"`
	RoleName        types.String `tfsdk:"role_name"`
	Email           types.String `tfsdk:"email"`
}

func (r *TeamMemberResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_team_member"
}

func (r *TeamMemberResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A Workshop team membership: an existing organization member added directly to a team. Does not cover the " +
			"email-invite flow (`POST .../members/invite`), which creates a separate, asynchronous `TeamInvitation` rather than a binding " +
			"this resource can manage.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Team membership ID.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The organization the team belongs to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"team_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The team this membership is on.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"user_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The (already an organization member) user being added to the team.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"role_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Custom role (`workshop_role`) to bind this membership to. Mutually exclusive in intent with `inherits_org_role` — the API does not enforce this, but setting both has unspecified precedence.",
			},
			"inherits_org_role": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Inherit the member's role from their organization membership instead of using `role_id`. Defaults to `false`.",
			},
			"status": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "One of `active`, `pending`, `suspended`.",
			},
			"role_name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Resolved display name of the bound role, if any.",
			},
			"email": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Email of the member, for reference.",
			},
		},
	}
}

func (r *TeamMemberResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *TeamMemberResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data TeamMemberResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	userID, diags := parseUUID("user_id", data.UserID)
	resp.Diagnostics.Append(diags...)
	roleID, diags := parseOptionalUUID("role_id", data.RoleID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.TeamsControllerAddMemberWithResponse(ctx, data.OrganizationID.ValueString(), data.TeamID.ValueString(), wsclient.AddTeamMemberDto{
		UserId:          userID,
		RoleId:          roleID,
		InheritsOrgRole: optionalBool(data.InheritsOrgRole),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to add team member", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON201 == nil {
		resp.Diagnostics.AddError("Unable to add team member", httpError("add team member", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, teamMemberModelFromAPI(data, *apiResp.JSON201))...)
}

func (r *TeamMemberResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data TeamMemberResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	member, diags := r.findMember(ctx, data.OrganizationID.ValueString(), data.TeamID.ValueString(), data.Id.ValueString())
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if member == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, teamMemberModelFromAPI(data, *member))...)
}

func (r *TeamMemberResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data TeamMemberResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	roleID, diags := parseOptionalUUID("role_id", data.RoleID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.TeamsControllerUpdateMemberRoleWithResponse(
		ctx, data.OrganizationID.ValueString(), data.TeamID.ValueString(), data.Id.ValueString(),
		wsclient.UpdateMemberRoleDto{
			RoleId:          roleID,
			InheritsOrgRole: optionalBool(data.InheritsOrgRole),
		},
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update team member", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to update team member", httpError("update team member", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, teamMemberModelFromAPI(data, *apiResp.JSON200))...)
}

func (r *TeamMemberResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data TeamMemberResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.TeamsControllerRemoveMemberWithResponse(ctx, data.OrganizationID.ValueString(), data.TeamID.ValueString(), data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to remove team member", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) && apiResp.StatusCode() != 404 {
		resp.Diagnostics.AddError("Unable to remove team member", httpError("remove team member", apiResp.HTTPResponse, apiResp.Body))
	}
}

// ImportState takes "<organization_id>/<team_id>/<member_id>".
func (r *TeamMemberResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, "/", 3)
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		resp.Diagnostics.AddError(
			"Unexpected Import Identifier",
			fmt.Sprintf("Expected import identifier of the form <organization_id>/<team_id>/<member_id>, got: %q", req.ID),
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("team_id"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[2])...)
}

func (r *TeamMemberResource) findMember(ctx context.Context, orgID, teamID, memberID string) (*wsclient.TeamMemberResponseDto, diag.Diagnostics) {
	var diags diag.Diagnostics
	apiResp, err := r.client.TeamsControllerGetTeamMembersWithResponse(ctx, orgID, teamID)
	if err != nil {
		diags.AddError("Unable to read team member", err.Error())
		return nil, diags
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		diags.AddError("Unable to read team member", httpError("read team member", apiResp.HTTPResponse, apiResp.Body))
		return nil, diags
	}
	for i, m := range *apiResp.JSON200 {
		if m.Id == memberID {
			return &(*apiResp.JSON200)[i], diags
		}
	}
	return nil, diags
}

func teamMemberModelFromAPI(plan TeamMemberResourceModel, m wsclient.TeamMemberResponseDto) TeamMemberResourceModel {
	model := plan
	model.Id = types.StringValue(m.Id)
	if m.UserId != nil {
		model.UserID = types.StringValue(*m.UserId)
	}
	model.Status = types.StringValue(string(m.Status))
	model.RoleName = stringValue(m.RoleName)
	model.Email = stringValue(m.Email)
	if m.RoleId != nil {
		model.RoleID = types.StringValue(*m.RoleId)
	} else {
		model.RoleID = types.StringNull()
	}
	if m.InheritsOrgRole != nil {
		model.InheritsOrgRole = types.BoolValue(*m.InheritsOrgRole)
	} else {
		model.InheritsOrgRole = types.BoolValue(false)
	}
	return model
}
