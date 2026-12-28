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
	_ resource.Resource                = &TeamResource{}
	_ resource.ResourceWithImportState = &TeamResource{}
)

func NewTeamResource() resource.Resource {
	return &TeamResource{}
}

// TeamResource manages a Workshop team (POST/GET/PATCH/DELETE
// teams/:organizationId[/:id], teams.controller.ts). See
// workshop_team_member for adding members to a team.
//
// PATCH /teams/:organizationId/:id returns TypeORM's UpdateResult, not the
// updated team (teams.service.ts's update() returns this.teamsRepository
// .update(...) directly, the same pre-existing shape as
// organizations.service.ts's update() — see workshop_organization's Update()
// for the identical workaround) — Update() here does a follow-up Read() for
// authoritative state. DELETE has the same untyped-result shape; its
// response body is likewise not relied on, only the status code.
//
// Note: Team.name has a database-level global unique constraint, not scoped
// to organization (team.entity.ts) — a name collision across two different
// organizations is a pre-existing backend quirk, not something this resource
// works around or fixes.
type TeamResource struct {
	client *wsclient.ClientWithResponses
}

type TeamResourceModel struct {
	Id             types.String `tfsdk:"id"`
	OrganizationID types.String `tfsdk:"organization_id"`
	Name           types.String `tfsdk:"name"`
	Description    types.String `tfsdk:"description"`
	CreatedBy      types.String `tfsdk:"created_by"`
}

func (r *TeamResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_team"
}

func (r *TeamResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A Workshop team within an organization. See `workshop_team_member` for adding members. Note: team names " +
			"are unique across the whole Workshop instance, not just within an organization (a pre-existing backend quirk).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Team ID.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The organization this team belongs to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Team name. Unique across the whole Workshop instance, not just within the organization.",
			},
			"description": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Team description.",
			},
			"created_by": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "ID of the user who created the team.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *TeamResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *TeamResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data TeamResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.TeamsControllerCreateWithResponse(ctx, wsclient.CreateTeamDto{
		Name:           data.Name.ValueString(),
		Description:    optionalString(data.Description),
		OrganizationId: data.OrganizationID.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create team", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON201 == nil {
		resp.Diagnostics.AddError("Unable to create team", httpError("create team", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, teamModelFromEntity(*apiResp.JSON201))...)
}

func (r *TeamResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data TeamResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	team, diags := r.readTeam(ctx, data.OrganizationID.ValueString(), data.Id.ValueString())
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if team == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, teamModelFromResponseDto(*team))...)
}

func (r *TeamResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data TeamResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateResp, err := r.client.TeamsControllerUpdateWithResponse(ctx, data.OrganizationID.ValueString(), data.Id.ValueString(), wsclient.UpdateTeamDto{
		Name:        optionalString(data.Name),
		Description: optionalString(data.Description),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to update team", err.Error())
		return
	}
	if !isSuccess(updateResp.StatusCode()) {
		resp.Diagnostics.AddError("Unable to update team", httpError("update team", updateResp.HTTPResponse, updateResp.Body))
		return
	}

	team, diags := r.readTeam(ctx, data.OrganizationID.ValueString(), data.Id.ValueString())
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if team == nil {
		resp.Diagnostics.AddError("Team not found", fmt.Sprintf("Team %s no longer exists after update", data.Id.ValueString()))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, teamModelFromResponseDto(*team))...)
}

func (r *TeamResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data TeamResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.TeamsControllerRemoveWithResponse(ctx, data.OrganizationID.ValueString(), data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete team", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) && apiResp.StatusCode() != 404 {
		resp.Diagnostics.AddError("Unable to delete team", httpError("delete team", apiResp.HTTPResponse, apiResp.Body))
	}
}

// ImportState takes "<organization_id>/<id>".
func (r *TeamResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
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

func (r *TeamResource) readTeam(ctx context.Context, orgID, id string) (*wsclient.TeamsResponseDto, diag.Diagnostics) {
	var diags diag.Diagnostics
	apiResp, err := r.client.TeamsControllerFindOneWithResponse(ctx, orgID, id)
	if err != nil {
		diags.AddError("Unable to read team", err.Error())
		return nil, diags
	}
	if apiResp.StatusCode() == 404 || apiResp.JSON200 == nil {
		return nil, diags
	}
	if !isSuccess(apiResp.StatusCode()) {
		diags.AddError("Unable to read team", httpError("read team", apiResp.HTTPResponse, apiResp.Body))
		return nil, diags
	}
	return apiResp.JSON200, diags
}

func teamModelFromEntity(t wsclient.Team) TeamResourceModel {
	return TeamResourceModel{
		Id:             types.StringValue(t.Id),
		OrganizationID: types.StringValue(t.OrganizationId),
		Name:           types.StringValue(t.Name),
		Description:    stringValue(t.Description),
		CreatedBy:      types.StringValue(t.CreatedBy),
	}
}

func teamModelFromResponseDto(t wsclient.TeamsResponseDto) TeamResourceModel {
	return TeamResourceModel{
		Id:             types.StringValue(t.Id),
		OrganizationID: types.StringValue(t.OrganizationId),
		Name:           types.StringValue(t.Name),
		Description:    stringValue(t.Description),
		CreatedBy:      types.StringValue(t.CreatedBy),
	}
}
