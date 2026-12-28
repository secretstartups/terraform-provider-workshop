package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	openapi_types "github.com/oapi-codegen/runtime/types"
	wsclient "github.com/secretstartups/terraform-provider-workshop/internal/client"
)

var (
	_ resource.Resource                = &DomainResource{}
	_ resource.ResourceWithImportState = &DomainResource{}
)

func NewDomainResource() resource.Resource {
	return &DomainResource{}
}

// DomainResource manages a Workshop domain (domains.controller.ts).
//
// IMPORTANT — real money: `source = "register"` purchases a domain through a
// real registrar (Namecheap, or the organization's own Cloudflare account)
// the moment `terraform apply` runs, with no dry-run; for Cloudflare it is
// explicitly non-refundable (domains.service.ts/registerDomain). This is the
// resource's MarkdownDescription's first paragraph (not buried below the
// fold), repeated on `source`/`provider_name`/`confirm`/`years`, and flagged
// prominently in the provider README's Open Items. It is not exercised by
// this milestone's acceptance tests or smoke tests — only `source =
// "connect"` and `"import"` are, which touch no money.
//
// Otherwise: either purchased through a registrar ("register"), an existing
// domain pointed at Workshop and verified by TXT record ("connect"), or
// picked up from a connected Cloudflare account's zone ("import").
//
// These three flows take genuinely different request shapes and, for
// "import", a genuinely different cardinality — POST .../import takes a
// batch of zoneIds and returns one Domain per zone. The single-resource
// design still holds for "import" here because this resource's zone_id
// takes exactly one zone id per resource (one Domain in, one Domain out);
// managing several zones is just several workshop_domain resources. The
// deviation worth flagging: every route on this controller answers
// `{success, data}` rather than the bare entity (unlike organizations/
// projects/environments/services) — see domains/dto/domain-response.dto.ts
// added in this milestone to type that envelope for the generated client.
//
// The whole resource is immutable after creation: DomainsController has no
// PATCH for name/source/registrar/provider, only narrowly-scoped follow-ups
// (verify, renew, registration/check, dns/*). Every input attribute below is
// therefore RequiresReplace, and Update() is a defensive no-op re-read.
type DomainResource struct {
	client *wsclient.ClientWithResponses
}

type DomainResourceModel struct {
	Id             types.String `tfsdk:"id"`
	OrganizationID types.String `tfsdk:"organization_id"`
	Name           types.String `tfsdk:"name"`
	Source         types.String `tfsdk:"source"`
	Provider       types.String `tfsdk:"provider_name"`
	Confirm        types.String `tfsdk:"confirm"`
	Years          types.Int64  `tfsdk:"years"`
	FirstName      types.String `tfsdk:"first_name"`
	LastName       types.String `tfsdk:"last_name"`
	Email          types.String `tfsdk:"email"`
	Address        types.String `tfsdk:"address"`
	City           types.String `tfsdk:"city"`
	StateProvince  types.String `tfsdk:"state_province"`
	PostalCode     types.String `tfsdk:"postal_code"`
	Country        types.String `tfsdk:"country"`
	Phone          types.String `tfsdk:"phone"`
	ZoneID         types.String `tfsdk:"zone_id"`
	IntegrationID  types.String `tfsdk:"integration_id"`

	Type              types.String `tfsdk:"type"`
	Status            types.String `tfsdk:"status"`
	Registrar         types.String `tfsdk:"registrar"`
	DnsProvider       types.String `tfsdk:"dns_provider"`
	VerificationToken types.String `tfsdk:"verification_token"`
	VerificationHost  types.String `tfsdk:"verification_host"`
}

func (r *DomainResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domain"
}

func (r *DomainResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "⚠️ **`source = \"register\"` spends real money.** It purchases a real domain through a real registrar " +
			"(Workshop's own Namecheap account, or the organization's own connected Cloudflare account) the moment `terraform apply` " +
			"runs — there is no dry-run, no sandbox mode, and `terraform plan` cannot show you a purchase confirmation screen the way a " +
			"browser checkout would. For `provider_name = \"cloudflare\"` the purchase is explicitly **non-refundable**. `terraform " +
			"destroy` only removes Workshop's record of the domain (`DELETE /domains/:id`) — it does not, and cannot, cancel the " +
			"purchase or get your money back from the registrar. Do not use `source = \"register\"` outside of a controlled, " +
			"intentional purchase you have budget for; see the provider README's Open Items for more. `source = \"connect\"` and " +
			"`source = \"import\"` touch no money and are safe to use freely.\n\n" +
			"A Workshop domain: purchased, connected (verified by TXT record) or imported from a connected Cloudflare account. " +
			"Immutable after creation — every attribute forces replacement. See `workshop_domain_dns_record` for its DNS records.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Domain ID.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The organization this domain belongs to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The domain name (FQDN), e.g. `example.com`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"source": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "How the domain is acquired: `register` (⚠️ purchase through a registrar — spends real money, see the resource description above), `connect` (point an existing domain at Workshop, verified by TXT record — no cost) or `import` (pick up one zone from a connected Cloudflare account — no cost).",
				Validators: []validator.String{
					stringvalidator.OneOf("register", "connect", "import"),
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"provider_name": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "With `source = \"register\"` only: `namecheap` (default, needs the registrant fields below) or `cloudflare` (uses the organization's own Cloudflare account; needs `confirm`, and is ⚠️ **non-refundable**). Named `provider_name` rather than `provider` — the latter is a reserved resource meta-argument in Terraform.",
				Validators: []validator.String{
					stringvalidator.OneOf("namecheap", "cloudflare"),
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"confirm": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "⚠️ Required with `source = \"register\"` and `provider_name = \"cloudflare\"`: the domain name again, confirming a purchase that is **non-refundable** once `terraform apply` runs. Setting this is a deliberate statement of intent to spend real money — do not set it in example code, test fixtures, or generated configuration you have not reviewed.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"years": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "With `source = \"register\"` and the default `namecheap` provider: registration term, 1-10 years (default 1) — ⚠️ a longer term costs more at registration time. Ignored for `cloudflare`, which always registers for one year.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"first_name": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "Registrant first name. Required with `source = \"register\"` and `provider_name = \"namecheap\"`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"last_name": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "Registrant last name. Required with `source = \"register\"` and `provider_name = \"namecheap\"`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"email": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "Registrant email. Required with `source = \"register\"` and `provider_name = \"namecheap\"`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"address": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "Registrant street address. Required with `source = \"register\"` and `provider_name = \"namecheap\"`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"city": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "Registrant city. Required with `source = \"register\"` and `provider_name = \"namecheap\"`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"state_province": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "Registrant state/province. Required with `source = \"register\"` and `provider_name = \"namecheap\"`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"postal_code": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "Registrant postal code. Required with `source = \"register\"` and `provider_name = \"namecheap\"`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"country": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Registrant country code, e.g. `US`. Required with `source = \"register\"` and `provider_name = \"namecheap\"`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"phone": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "Registrant phone, format `+CountryCode.Number` (e.g. `+1.2125551234`). Required with `source = \"register\"` and `provider_name = \"namecheap\"`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"zone_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "With `source = \"import\"`: the Cloudflare zone id to import. Exactly one per resource.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"integration_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "With `source = \"import\"`: the Cloudflare integration to import from; unset uses the organization's first.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"type": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`purchased` or `connected`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"status": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "One of `active`, `pending_verification`, `registering`, `action_required`, `failed`, `expired`.",
			},
			"registrar": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Who it was bought through: `namecheap`, `cloudflare` or `external`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"dns_provider": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Where its DNS records live: `namecheap`, `cloudflare` or `external`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"verification_token": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "With `source = \"connect\"`, until verified: the TXT record value to publish at `verification_host`.",
			},
			"verification_host": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "With `source = \"connect\"`: the TXT record host to publish `verification_token` at (`_workshop-verify.<name>`).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *DomainResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *DomainResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data DomainResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	orgID := data.OrganizationID.ValueString()

	switch data.Source.ValueString() {
	case "register":
		var email *openapi_types.Email
		if !data.Email.IsNull() && !data.Email.IsUnknown() {
			e := openapi_types.Email(data.Email.ValueString())
			email = &e
		}
		var apiProvider *wsclient.RegisterDomainDtoProvider
		if !data.Provider.IsNull() && !data.Provider.IsUnknown() {
			p := wsclient.RegisterDomainDtoProvider(data.Provider.ValueString())
			apiProvider = &p
		}

		apiResp, err := r.client.DomainsControllerRegisterDomainWithResponse(ctx, orgID, wsclient.RegisterDomainDto{
			Domain:        data.Name.ValueString(),
			Provider:      apiProvider,
			Confirm:       optionalString(data.Confirm),
			Years:         optionalFloat32(data.Years),
			FirstName:     optionalString(data.FirstName),
			LastName:      optionalString(data.LastName),
			Email:         email,
			Address:       optionalString(data.Address),
			City:          optionalString(data.City),
			StateProvince: optionalString(data.StateProvince),
			PostalCode:    optionalString(data.PostalCode),
			Country:       optionalString(data.Country),
			Phone:         optionalString(data.Phone),
		})
		if err != nil {
			resp.Diagnostics.AddError("Unable to register domain", err.Error())
			return
		}
		if !isSuccess(apiResp.StatusCode()) || apiResp.JSON201 == nil {
			resp.Diagnostics.AddError("Unable to register domain", httpError("register domain", apiResp.HTTPResponse, apiResp.Body))
			return
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, domainModelFromAPI(data, apiResp.JSON201.Data))...)

	case "connect":
		apiResp, err := r.client.DomainsControllerConnectDomainWithResponse(ctx, orgID, wsclient.ConnectDomainDto{
			Domain: data.Name.ValueString(),
		})
		if err != nil {
			resp.Diagnostics.AddError("Unable to connect domain", err.Error())
			return
		}
		if !isSuccess(apiResp.StatusCode()) || apiResp.JSON201 == nil {
			resp.Diagnostics.AddError("Unable to connect domain", httpError("connect domain", apiResp.HTTPResponse, apiResp.Body))
			return
		}

		// connectDomain's response is a narrow {id, name, status, verification}
		// shape, not the full Domain entity (domains.controller.ts) — read it
		// back to populate registrar/dnsProvider/type/etc., the same
		// read-after-write pattern used where an endpoint returns less than
		// the full entity.
		domain, diags := r.readDomain(ctx, apiResp.JSON201.Data.Id, orgID)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, domainModelFromAPI(data, *domain))...)

	case "import":
		zoneID := data.ZoneID.ValueString()
		if zoneID == "" {
			resp.Diagnostics.AddAttributeError(path.Root("zone_id"), "Missing zone_id", `zone_id is required when source = "import"`)
			return
		}
		var integrationID *openapi_types.UUID
		if !data.IntegrationID.IsNull() && !data.IntegrationID.IsUnknown() {
			id, diags := parseUUID("integration_id", data.IntegrationID)
			resp.Diagnostics.Append(diags...)
			if resp.Diagnostics.HasError() {
				return
			}
			integrationID = &id
		}

		apiResp, err := r.client.DomainsControllerImportDomainsWithResponse(ctx, orgID, wsclient.ImportDomainsDto{
			ZoneIds:       []string{zoneID},
			IntegrationId: integrationID,
		})
		if err != nil {
			resp.Diagnostics.AddError("Unable to import domain", err.Error())
			return
		}
		if !isSuccess(apiResp.StatusCode()) || apiResp.JSON201 == nil {
			resp.Diagnostics.AddError("Unable to import domain", httpError("import domain", apiResp.HTTPResponse, apiResp.Body))
			return
		}
		imported := apiResp.JSON201.Data
		if len(imported) == 0 {
			resp.Diagnostics.AddError(
				"No domain imported",
				fmt.Sprintf("Cloudflare zone %q produced no domain — it may already be imported, or the zone has no matching domain.", zoneID),
			)
			return
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, domainModelFromAPI(data, imported[0]))...)

	default:
		resp.Diagnostics.AddAttributeError(path.Root("source"), "Invalid source", `source must be one of "register", "connect" or "import"`)
	}
}

func (r *DomainResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data DomainResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	domain, diags := r.readDomain(ctx, data.Id.ValueString(), data.OrganizationID.ValueString())
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if domain == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, domainModelFromAPI(data, *domain))...)
}

// Update is never reached in practice — every configurable attribute is
// RequiresReplace — but is implemented defensively in case Terraform core
// ever calls it (e.g. a future computed-only attribute drift).
func (r *DomainResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data DomainResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	domain, diags := r.readDomain(ctx, data.Id.ValueString(), data.OrganizationID.ValueString())
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if domain == nil {
		resp.Diagnostics.AddError("Domain not found", fmt.Sprintf("Domain %s no longer exists", data.Id.ValueString()))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, domainModelFromAPI(data, *domain))...)
}

func (r *DomainResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data DomainResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.DomainsControllerRemoveDomainWithResponse(ctx, data.Id.ValueString(), &wsclient.DomainsControllerRemoveDomainParams{
		OrgId: data.OrganizationID.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete domain", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) && apiResp.StatusCode() != 404 {
		resp.Diagnostics.AddError("Unable to delete domain", httpError("delete domain", apiResp.HTTPResponse, apiResp.Body))
	}
}

// ImportState takes "<organization_id>/<domain_id>".
func (r *DomainResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError(
			"Unexpected Import Identifier",
			fmt.Sprintf("Expected import identifier of the form <organization_id>/<domain_id>, got: %q", req.ID),
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

func (r *DomainResource) readDomain(ctx context.Context, id, orgID string) (*wsclient.Domain, diag.Diagnostics) {
	var diags diag.Diagnostics

	apiResp, err := r.client.DomainsControllerGetDomainWithResponse(ctx, id, &wsclient.DomainsControllerGetDomainParams{OrgId: orgID})
	if err != nil {
		diags.AddError("Unable to read domain", err.Error())
		return nil, diags
	}
	if apiResp.StatusCode() == 404 {
		return nil, diags
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		diags.AddError("Unable to read domain", httpError("read domain", apiResp.HTTPResponse, apiResp.Body))
		return nil, diags
	}
	d := apiResp.JSON200.Data
	return &d, diags
}

// domainModelFromAPI keeps the plan's write-only / input-only attributes
// (source, provider, registrant fields, zone_id, ...) and overlays the
// entity's own state, plus the derived verification_host formula
// domains.controller.ts's connectDomain uses (`_workshop-verify.<name>`),
// which GET /domains/:id does not itself return.
func domainModelFromAPI(plan DomainResourceModel, d wsclient.Domain) DomainResourceModel {
	model := plan
	model.Id = types.StringValue(d.Id)
	model.Name = types.StringValue(d.Name)
	model.Type = types.StringValue(string(d.Type))
	model.Status = types.StringValue(string(d.Status))
	model.Registrar = types.StringValue(string(d.Registrar))
	model.DnsProvider = types.StringValue(string(d.DnsProvider))
	model.VerificationHost = types.StringValue(fmt.Sprintf("_workshop-verify.%s", d.Name))
	if d.VerificationToken != nil {
		model.VerificationToken = types.StringValue(*d.VerificationToken)
	} else {
		model.VerificationToken = types.StringNull()
	}
	return model
}
