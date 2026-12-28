package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	wsclient "github.com/secretstartups/terraform-provider-workshop/internal/client"
)

const (
	defaultEndpoint = "https://api.workshop.secretstartups.org"

	envEndpoint       = "WORKSHOP_API_URL"
	envAPIToken       = "WORKSHOP_API_TOKEN"
	envOrganizationID = "WORKSHOP_ORGANIZATION_ID"
)

var _ provider.Provider = &WorkshopProvider{}

// WorkshopProvider implements the Terraform provider for the Workshop
// DevOps platform API (workshop-be).
type WorkshopProvider struct {
	// version is set to the provider version on release, "dev" when the
	// provider is built and run locally, and "test" during acceptance tests.
	version string
}

// WorkshopProviderModel describes the provider configuration block.
//
//	provider "workshop" {
//	  endpoint        = "..."
//	  api_token       = "..."
//	  organization_id = "..."
//	}
//
// Every field also falls back to an environment variable (WORKSHOP_API_URL,
// WORKSHOP_API_TOKEN, WORKSHOP_ORGANIZATION_ID) matching the names
// workshop-mcp already uses, so credentials are consistent across tools.
type WorkshopProviderModel struct {
	Endpoint       types.String `tfsdk:"endpoint"`
	APIToken       types.String `tfsdk:"api_token"`
	OrganizationID types.String `tfsdk:"organization_id"`
}

func (p *WorkshopProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "workshop"
	resp.Version = p.version
}

func (p *WorkshopProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages resources on the [Workshop](https://workshop.secretstartups.org) DevOps platform: organizations, projects, environments, services, domains, API tokens, teams and roles, and (in later releases) infrastructure.",
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				MarkdownDescription: "Base URL of the Workshop deployment (e.g. `https://api.workshop.example.com`), without the `/api/v1` version prefix — the provider's generated client already includes it on every request, and strips a trailing `/api/v1` from this value if given one. Defaults to `" + defaultEndpoint + "`. May also be set with the `" + envEndpoint + "` environment variable.",
				Optional:            true,
			},
			"api_token": schema.StringAttribute{
				MarkdownDescription: "A Workshop personal API token (Settings → API Tokens in the Workshop UI). May also be set with the `" + envAPIToken + "` environment variable.",
				Optional:            true,
				Sensitive:           true,
			},
			"organization_id": schema.StringAttribute{
				MarkdownDescription: "The default organization ID sent as the `x-organization-id` header. Required by most resources unless they accept their own `organization_id` attribute. May also be set with the `" + envOrganizationID + "` environment variable.",
				Optional:            true,
			},
		},
	}
}

func (p *WorkshopProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var data WorkshopProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	endpoint := firstNonEmpty(data.Endpoint.ValueString(), os.Getenv(envEndpoint), defaultEndpoint)
	apiToken := firstNonEmpty(data.APIToken.ValueString(), os.Getenv(envAPIToken))
	organizationID := firstNonEmpty(data.OrganizationID.ValueString(), os.Getenv(envOrganizationID))

	if apiToken == "" {
		resp.Diagnostics.AddError(
			"Missing Workshop API token",
			"Set the provider's api_token attribute or the "+envAPIToken+" environment variable.",
		)
		return
	}

	client, err := wsclient.New(wsclient.Config{
		Endpoint:       endpoint,
		APIToken:       apiToken,
		OrganizationID: organizationID,
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create Workshop API client", err.Error())
		return
	}

	resp.DataSourceData = client
	resp.ResourceData = client
}

func (p *WorkshopProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewOrganizationResource,
		NewProjectResource,
		NewEnvironmentResource,
		NewServiceResource,
		NewServiceEnvironmentResource,
		NewServiceVariableResource,
		NewDomainResource,
		NewDomainDnsRecordResource,
		NewApiTokenResource,
		NewTeamResource,
		NewTeamMemberResource,
		NewRoleResource,
		NewClusterResource,
	}
}

func (p *WorkshopProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewOrganizationDataSource,
		NewProjectDataSource,
		NewSecretDataSource,
	}
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &WorkshopProvider{version: version}
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
