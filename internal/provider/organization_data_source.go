package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	wsclient "github.com/secretstartups/terraform-provider-workshop/internal/client"
)

var _ datasource.DataSource = &OrganizationDataSource{}

func NewOrganizationDataSource() datasource.DataSource {
	return &OrganizationDataSource{}
}

// OrganizationDataSource looks up an existing Workshop organization by ID
// (GET /organizations/:id, organizations.controller.ts) — for referencing an
// organization this provider did not create, without importing it as a
// workshop_organization resource.
type OrganizationDataSource struct {
	client *wsclient.ClientWithResponses
}

type OrganizationDataSourceModel struct {
	Id          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Size        types.String `tfsdk:"size"`
	Website     types.String `tfsdk:"website"`
}

func (d *OrganizationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization"
}

func (d *OrganizationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up an existing Workshop organization by ID.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Organization ID.",
			},
			"name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Organization name.",
			},
			"description": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Organization description.",
			},
			"size": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Free-text company size, as shown in the Workshop UI.",
			},
			"website": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Organization website URL.",
			},
		},
	}
}

func (d *OrganizationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *OrganizationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data OrganizationDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := d.client.OrganizationsControllerFindOneWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read organization", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to read organization", httpError("read organization", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	org := *apiResp.JSON200
	data.Name = types.StringValue(org.Name)
	data.Description = stringValue(org.Description)
	data.Size = stringValue(org.Size)
	data.Website = stringValue(org.Website)

	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}
