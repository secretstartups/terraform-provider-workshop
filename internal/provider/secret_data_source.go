package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	wsclient "github.com/secretstartups/terraform-provider-workshop/internal/client"
)

var _ datasource.DataSource = &SecretDataSource{}

func NewSecretDataSource() datasource.DataSource {
	return &SecretDataSource{}
}

// SecretDataSource looks up a Workshop secret's metadata — never its value
// (secrets.controller.ts, `GET /secrets/:name`).
//
// Deliberately metadata-only, by construction rather than by extra filtering
// in this provider: `SecretResponseDto` (what this route returns) has no
// `value` field at all — only `GET /secrets/:name/value` does
// (`SecretWithValueDto`, gated behind the higher `Action.Manage` permission
// and audited as `READ_SECRET`), and this data source never calls that
// route. So there is no `value` attribute to accidentally land in Terraform
// state, now or if a future change to this file tried to add one without
// also changing which backend route it calls.
//
// Secrets are addressed by organization + project + environment (+ optional
// service override), all as the real API's query parameters — a different
// scoping shape than every resource in this provider, which are path- or
// body-scoped.
type SecretDataSource struct {
	client *wsclient.ClientWithResponses
}

type SecretDataSourceModel struct {
	OrganizationID  types.String `tfsdk:"organization_id"`
	ProjectID       types.String `tfsdk:"project_id"`
	EnvironmentName types.String `tfsdk:"environment_name"`
	ServiceName     types.String `tfsdk:"service_name"`
	Name            types.String `tfsdk:"name"`

	Description types.String `tfsdk:"description"`
	Scope       types.String `tfsdk:"scope"`
	MaskedValue types.String `tfsdk:"masked_value"`
	Version     types.Int64  `tfsdk:"version"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
	CreatedBy   types.String `tfsdk:"created_by"`
	Inherited   types.Bool   `tfsdk:"inherited"`
}

func (d *SecretDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_secret"
}

func (d *SecretDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up a Workshop secret's metadata by name — never its value. There is no `value` attribute on this " +
			"data source: the backend route it calls (`GET /secrets/:name`) only ever returns a masked placeholder, so a secret's real " +
			"value can never end up unencrypted in Terraform state through this data source.",
		Attributes: map[string]schema.Attribute{
			"organization_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Organization ID.",
			},
			"project_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Project ID.",
			},
			"environment_name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Environment name.",
			},
			"service_name": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Look up a service-scoped override instead of the environment default. Requires the `SecretOverride` permission in addition to `Secret` read.",
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Secret name.",
			},
			"description": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Secret description.",
			},
			"scope": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`environment` or `service`.",
			},
			"masked_value": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Fixed masked placeholder (`••••••••`) — never the real value.",
			},
			"version": schema.Int64Attribute{
				Computed:            true,
				MarkdownDescription: "Current version number.",
			},
			"created_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Creation timestamp.",
			},
			"updated_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Last update timestamp.",
			},
			"created_by": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "User who created the secret.",
			},
			"inherited": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "True when this secret is inherited (read-only) from a source project the environment was cloned/forked from.",
			},
		},
	}
}

func (d *SecretDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *SecretDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data SecretDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	orgID, diags := parseUUID("organization_id", data.OrganizationID)
	resp.Diagnostics.Append(diags...)
	projectID, diags := parseUUID("project_id", data.ProjectID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := d.client.SecretsControllerGetSecretWithResponse(ctx, data.Name.ValueString(), &wsclient.SecretsControllerGetSecretParams{
		OrganizationId:  orgID,
		ProjectId:       projectID,
		EnvironmentName: data.EnvironmentName.ValueString(),
		ServiceName:     optionalString(data.ServiceName),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to read secret", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to read secret", httpError("read secret", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	s := *apiResp.JSON200
	data.Description = stringValue(s.Description)
	data.Scope = types.StringValue(string(s.Scope))
	data.MaskedValue = types.StringValue(s.MaskedValue)
	data.Version = types.Int64Value(int64(s.Version))
	data.CreatedAt = types.StringValue(s.CreatedAt)
	data.UpdatedAt = types.StringValue(s.UpdatedAt)
	data.CreatedBy = stringValue(s.CreatedBy)
	if s.Inherited != nil {
		data.Inherited = types.BoolValue(*s.Inherited)
	} else {
		data.Inherited = types.BoolValue(false)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}
