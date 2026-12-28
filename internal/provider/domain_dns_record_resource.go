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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	wsclient "github.com/secretstartups/terraform-provider-workshop/internal/client"
)

var (
	_ resource.Resource                = &DomainDnsRecordResource{}
	_ resource.ResourceWithImportState = &DomainDnsRecordResource{}
)

func NewDomainDnsRecordResource() resource.Resource {
	return &DomainDnsRecordResource{}
}

// DomainDnsRecordResource manages one DNS record on a Workshop domain
// (POST/PUT/DELETE /domains/:id/dns/records[/:recordId],
// domains.controller.ts). The domain must be `active` (verified) before its
// DNS can be managed — domains.service.ts's dnsOf() refuses otherwise.
//
// There is no single-record GET: Read fetches every record for the domain
// (GET /domains/:id/dns) and finds this one by id. The id itself comes back
// from create (dns-record.ts's `create()` on every provider — for Namecheap,
// which has no record ids of its own, it is a deterministic hash of the
// record's content, contentId() in domains/providers/dns-record.ts).
type DomainDnsRecordResource struct {
	client *wsclient.ClientWithResponses
}

type DomainDnsRecordResourceModel struct {
	Id             types.String `tfsdk:"id"`
	DomainID       types.String `tfsdk:"domain_id"`
	OrganizationID types.String `tfsdk:"organization_id"`
	Type           types.String `tfsdk:"type"`
	Host           types.String `tfsdk:"host"`
	Value          types.String `tfsdk:"value"`
	Ttl            types.Int64  `tfsdk:"ttl"`
	Priority       types.Int64  `tfsdk:"priority"`
	MxPref         types.Int64  `tfsdk:"mx_pref"`
	Proxied        types.Bool   `tfsdk:"proxied"`
}

func (r *DomainDnsRecordResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domain_dns_record"
}

func (r *DomainDnsRecordResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "One DNS record on a Workshop domain. The domain must be `active` (verified) first.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The record's provider-assigned id (a content hash for Namecheap, which has none of its own).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"domain_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The domain this record belongs to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"organization_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The organization the domain belongs to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"type": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Record type: one of `A`, `AAAA`, `CNAME`, `ALIAS`, `MX`, `TXT`, `NS`, `CAA`, `SRV`, `URL`, `URL301`, `FRAME`.",
				Validators: []validator.String{
					stringvalidator.OneOf("A", "AAAA", "CNAME", "ALIAS", "MX", "TXT", "NS", "CAA", "SRV", "URL", "URL301", "FRAME"),
				},
			},
			"host": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Relative to the domain: `@` is the domain itself.",
			},
			"value": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Record value, e.g. an IP address or target hostname.",
			},
			"ttl": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(300),
				MarkdownDescription: "Seconds; `1` means automatic on Cloudflare. Defaults to `300`.",
			},
			"priority": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "MX priority.",
			},
			"mx_pref": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "MX priority (older name of `priority`).",
			},
			"proxied": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Cloudflare only: serve through Cloudflare's proxy.",
			},
		},
	}
}

func (r *DomainDnsRecordResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *DomainDnsRecordResource) dto(data DomainDnsRecordResourceModel) wsclient.DnsRecordDto {
	return wsclient.DnsRecordDto{
		Type:     wsclient.DnsRecordDtoType(data.Type.ValueString()),
		Host:     data.Host.ValueString(),
		Value:    data.Value.ValueString(),
		Ttl:      optionalFloat32(data.Ttl),
		Priority: optionalFloat32(data.Priority),
		MxPref:   optionalFloat32(data.MxPref),
		Proxied:  data.Proxied.ValueBoolPointer(),
	}
}

func (r *DomainDnsRecordResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data DomainDnsRecordResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.DomainsControllerCreateDnsRecordWithResponse(
		ctx,
		data.DomainID.ValueString(),
		&wsclient.DomainsControllerCreateDnsRecordParams{OrgId: data.OrganizationID.ValueString()},
		r.dto(data),
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create DNS record", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON201 == nil {
		resp.Diagnostics.AddError("Unable to create DNS record", httpError("create DNS record", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, dnsRecordModelFromAPI(data, apiResp.JSON201.Data))...)
}

func (r *DomainDnsRecordResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data DomainDnsRecordResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	record, diags := r.findRecord(ctx, data.DomainID.ValueString(), data.OrganizationID.ValueString(), data.Id.ValueString())
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if record == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, dnsRecordModelFromAPI(data, *record))...)
}

func (r *DomainDnsRecordResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data DomainDnsRecordResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var state DomainDnsRecordResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.DomainsControllerUpdateDnsRecordWithResponse(
		ctx,
		data.DomainID.ValueString(),
		state.Id.ValueString(),
		&wsclient.DomainsControllerUpdateDnsRecordParams{OrgId: data.OrganizationID.ValueString()},
		r.dto(data),
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update DNS record", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to update DNS record", httpError("update DNS record", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, dnsRecordModelFromAPI(data, apiResp.JSON200.Data))...)
}

func (r *DomainDnsRecordResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data DomainDnsRecordResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.DomainsControllerDeleteDnsRecordWithResponse(
		ctx,
		data.DomainID.ValueString(),
		data.Id.ValueString(),
		&wsclient.DomainsControllerDeleteDnsRecordParams{OrgId: data.OrganizationID.ValueString()},
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete DNS record", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) && apiResp.StatusCode() != 404 {
		resp.Diagnostics.AddError("Unable to delete DNS record", httpError("delete DNS record", apiResp.HTTPResponse, apiResp.Body))
	}
}

// ImportState takes "<organization_id>/<domain_id>/<record_id>".
func (r *DomainDnsRecordResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, "/", 3)
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		resp.Diagnostics.AddError(
			"Unexpected Import Identifier",
			fmt.Sprintf("Expected import identifier of the form <organization_id>/<domain_id>/<record_id>, got: %q", req.ID),
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("domain_id"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[2])...)
}

func (r *DomainDnsRecordResource) findRecord(ctx context.Context, domainID, orgID, recordID string) (*wsclient.DnsRecordEntryDto, diag.Diagnostics) {
	var diags diag.Diagnostics

	apiResp, err := r.client.DomainsControllerGetDnsWithResponse(ctx, domainID, &wsclient.DomainsControllerGetDnsParams{OrgId: orgID})
	if err != nil {
		diags.AddError("Unable to list DNS records", err.Error())
		return nil, diags
	}
	if apiResp.StatusCode() == 404 {
		return nil, diags
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		diags.AddError("Unable to list DNS records", httpError("list DNS records", apiResp.HTTPResponse, apiResp.Body))
		return nil, diags
	}

	for _, record := range apiResp.JSON200.Data {
		if record.Id != nil && *record.Id == recordID {
			rec := record
			return &rec, diags
		}
	}
	return nil, diags
}

func dnsRecordModelFromAPI(plan DomainDnsRecordResourceModel, record wsclient.DnsRecordEntryDto) DomainDnsRecordResourceModel {
	model := plan
	if record.Id != nil {
		model.Id = types.StringValue(*record.Id)
	}
	model.Type = types.StringValue(record.Type)
	model.Host = types.StringValue(record.Host)
	model.Value = types.StringValue(record.Value)
	model.Ttl = types.Int64Value(int64(record.Ttl))
	if record.Priority != nil {
		model.Priority = types.Int64Value(int64(*record.Priority))
	} else {
		model.Priority = types.Int64Null()
	}
	if record.Proxied != nil {
		model.Proxied = types.BoolValue(*record.Proxied)
	} else {
		model.Proxied = types.BoolNull()
	}
	return model
}
