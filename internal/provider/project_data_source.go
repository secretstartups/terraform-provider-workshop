package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	wsclient "github.com/secretstartups/terraform-provider-workshop/internal/client"
)

var _ datasource.DataSource = &ProjectDataSource{}

func NewProjectDataSource() datasource.DataSource {
	return &ProjectDataSource{}
}

// ProjectDataSource looks up an existing Workshop project by ID (GET
// /projects/:id, projects.controller.ts) — for referencing a project this
// provider did not create, without importing it as a workshop_project
// resource.
type ProjectDataSource struct {
	client *wsclient.ClientWithResponses
}

type ProjectDataSourceModel struct {
	Id             types.String `tfsdk:"id"`
	Name           types.String `tfsdk:"name"`
	Description    types.String `tfsdk:"description"`
	OrganizationID types.String `tfsdk:"organization_id"`
	TeamID         types.String `tfsdk:"team_id"`
}

func (d *ProjectDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (d *ProjectDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up an existing Workshop project by ID.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Project ID.",
			},
			"name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Project name.",
			},
			"description": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Project description.",
			},
			"organization_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The organization this project belongs to.",
			},
			"team_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The team that owns this project, if any.",
			},
		},
	}
}

func (d *ProjectDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*wsclient.ClientWithResponses)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Data Source Configure Type", fmt.Sprintf("Expected *client.ClientWithResponses, got: %T", req.ProviderData))
		return
	}
	d.client = client
}

func (d *ProjectDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data ProjectDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := d.client.ProjectsControllerFindOneWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read project", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to read project", httpError("read project", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	p := *apiResp.JSON200
	data.Name = types.StringValue(p.Name)
	data.Description = types.StringValue(p.Description)
	data.OrganizationID = types.StringValue(p.OrganizationId)
	if p.TeamId != nil {
		data.TeamID = types.StringValue(*p.TeamId)
	} else {
		data.TeamID = types.StringNull()
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}
