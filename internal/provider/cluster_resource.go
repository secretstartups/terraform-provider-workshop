package provider

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	wsclient "github.com/secretstartups/terraform-provider-workshop/internal/client"
)

var (
	_ resource.Resource                = &ClusterResource{}
	_ resource.ResourceWithImportState = &ClusterResource{}
)

func NewClusterResource() resource.Resource {
	return &ClusterResource{}
}

// ClusterResource registers an already-existing Kubernetes cluster with
// Workshop (infrastructures.controller.ts, `/infrastructures/clusters*`).
//
// v1 scope, deliberately conservative: only the two synchronous registration
// routes, `clusters/register-local` (`method = "local"`, a local `kind`
// cluster: endpoint + raw credentials, stored as-is — no cloud provisioning)
// and `clusters/register-private` (`method = "private"`, a VPN-only cluster
// with no stored endpoint or credentials, which arrive later over the
// tunnel). Both insert the cluster row with `status: "running"` immediately,
// in the same request/response cycle — confirmed by reading
// infrastructures.service.ts's registerLocalCluster()/registerPrivateCluster()
// — so, unlike the cloud-provisioning path (`POST clusters`, a real
// Terraform-apply runner job that leaves the cluster `creating` until a
// webhook or `resync` call lands it on `running`/`error`), no create-time
// waiter is needed here.
//
// Explicitly out of scope for v1, and why: `POST clusters` (cloud/self-managed
// provisioning) is a genuinely async, stateful runner-job pipeline
// (pending_approval → creating → running/error, with retry/resync) — a
// different kind of resource, not a bigger version of this one.
// `clusters/import` (connect an existing AWS/DigitalOcean/kubeconfig cluster)
// and `clusters/self-register` (token-exchange, called by the cluster's own
// agent, not by Terraform) both return a bare `{"type": "object"}` in the
// generated OpenAPI document — their result types are plain TS interfaces,
// not DTO classes, so oapi-codegen can't generate a typed response; fixing
// that needs new backend DTO classes, not just a decorator, so it was left
// flagged rather than fixed. `clusters/:id/adopt` (bring an imported cluster
// under Workshop's Terraform state) is its own async drift-check/plan flow.
//
// Quirk worth knowing, found while implementing this: `GET`, `PATCH` and
// `DELETE /infrastructures/clusters/:id` take no organization parameter at
// all (no path segment, no query param) — unlike every other resource in
// this provider, they trust the request's `x-organization-id` header alone
// (infrastructures.controller.ts's getCluster/updateCluster/deleteCluster →
// `req.organizationId`, set by the auth guard from that header). This
// resource's own `organization_id` attribute is sent in the body on create
// (both DTOs require it there) but plays no role in Read/Update/Delete — so
// it only works correctly when it matches the provider's own configured
// `organization_id`/`WORKSHOP_ORGANIZATION_ID`. Managing clusters in more
// than one organization from a single provider block will not work for this
// resource type; see the README's Open Items.
//
// Another quirk, also confirmed by reading infrastructures.service.ts rather
// than assumed: neither registration method sets `management` on the
// created row, so it defaults to `InfrastructureManagement.WORKSHOP` (the
// TypeORM column default) — not `EXTERNAL`, unlike `workshop_domain`'s
// imported/connected flows. That does not mean `terraform destroy` runs real
// infrastructure teardown here: `deleteCluster()` special-cases
// `provider === 'local'` (both registration methods set this) to skip the
// Terraform-destroy/runner-webhook path entirely and just delete the row
// after cleaning up Workshop-side bindings (service-environment links,
// manifest repo, observability config) — a different code path than
// `workshop_domain`/`workshop_team`'s `management: EXTERNAL` semantics, but
// the same practical result: no real cluster is ever touched by this
// resource's `Delete()`. For `register-local`, the comment in
// infrastructures.service.ts notes the expected flow is that the real `kind`
// cluster is already gone (deleted by whatever created it) before Workshop's
// record is removed.
//
// `name`, `description`, `tags`, `cluster_lifecycle`, `scheduled_deletion_at`,
// `runner_group_id` and `node_count` are updatable via `PATCH
// clusters/:id` (`UpdateClusterDto`), which the client types fully — no
// follow-up read needed, unlike `workshop_organization`/`workshop_team`.
// Connection/credential fields are immutable here (`RequiresReplace`): while
// `UpdateClusterDto` technically accepts a new `apiServerEndpoint`, this
// resource treats cluster identity as fixed, matching how this provider
// treats other credential-bearing resources (`workshop_api_token`,
// `workshop_domain`'s registrant fields) — recreate to rotate credentials.
type ClusterResource struct {
	client *wsclient.ClientWithResponses
}

type ClusterResourceModel struct {
	Id                       types.String `tfsdk:"id"`
	OrganizationID           types.String `tfsdk:"organization_id"`
	Method                   types.String `tfsdk:"method"`
	Name                     types.String `tfsdk:"name"`
	Description              types.String `tfsdk:"description"`
	ApiServerEndpoint        types.String `tfsdk:"api_server_endpoint"`
	CertificateAuthorityData types.String `tfsdk:"certificate_authority_data"`
	ClientCertificateData    types.String `tfsdk:"client_certificate_data"`
	ClientKeyData            types.String `tfsdk:"client_key_data"`
	KindClusterName          types.String `tfsdk:"kind_cluster_name"`
	KubernetesVersion        types.String `tfsdk:"kubernetes_version"`
	Distribution             types.String `tfsdk:"distribution"`
	NodeCount                types.Int64  `tfsdk:"node_count"`
	Tags                     types.Map    `tfsdk:"tags"`
	ClusterLifecycle         types.String `tfsdk:"cluster_lifecycle"`
	ScheduledDeletionAt      types.String `tfsdk:"scheduled_deletion_at"`
	RunnerGroupID            types.String `tfsdk:"runner_group_id"`
	Status                   types.String `tfsdk:"status"`
	Management               types.String `tfsdk:"management"`
}

func (r *ClusterResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cluster"
}

func (r *ClusterResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Registers an already-existing Kubernetes cluster with Workshop — v1 covers only `register-local` and " +
			"`register-private` (see the resource's doc comment for the full scope and the quirks found implementing it); " +
			"provisioning a new cluster from a cloud provider, or connecting/importing one via `clusters/import`, is not yet modeled. " +
			"⚠️ This resource's `organization_id` is only used on create — `Read`/`Update`/`Delete` rely entirely on the provider's own " +
			"`organization_id`/`WORKSHOP_ORGANIZATION_ID`, so it only behaves correctly when the two match.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Cluster ID.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The organization this cluster belongs to. Sent on create only — see the resource description.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"method": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "How the cluster is registered: `local` (a local `kind` cluster — endpoint and credentials required) or `private` (a VPN-only cluster — no endpoint or credentials stored here; they arrive later over the tunnel).",
				Validators: []validator.String{
					stringvalidator.OneOf("local", "private"),
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Cluster name, unique within the organization.",
			},
			"description": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Free-text description.",
			},
			"api_server_endpoint": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "With `method = \"local\"`: the cluster's Kubernetes API server URL. Required for `local`, unused for `private`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()},
			},
			"certificate_authority_data": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "With `method = \"local\"`: base64 cluster CA certificate. Required for `local`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"client_certificate_data": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "With `method = \"local\"`: base64 client certificate. Required for `local`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"client_key_data": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "With `method = \"local\"`: base64 client private key. Required for `local`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"kind_cluster_name": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "With `method = \"local\"`: the local `kind` cluster's own name. Required for `local`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"kubernetes_version": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "With `method = \"private\"`: the Kubernetes version reported by the CLI, e.g. `v1.31.2`. Ignored for `local`, which is always stored as `local`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()},
			},
			"distribution": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "With `method = \"private\"`: how the cluster was created, e.g. `k3s`, `on-prem`. Ignored for `local`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()},
			},
			"node_count": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Node count. Defaults to 1. Updatable.",
			},
			"tags": schema.MapAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Free-form tags. Updatable.",
			},
			"cluster_lifecycle": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "`persistent` (default) or `ephemeral`. Updatable. Named `cluster_lifecycle` rather than `lifecycle` — the latter is a reserved meta-argument block name in Terraform resource syntax.",
				Validators: []validator.String{
					stringvalidator.OneOf("persistent", "ephemeral"),
				},
			},
			"scheduled_deletion_at": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "With `cluster_lifecycle = \"ephemeral\"`: RFC3339 timestamp this cluster's record should be deleted at. Updatable.",
			},
			"runner_group_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Runner group to run this cluster's Helm/IaC jobs on. Mainly relevant for `method = \"private\"`, which registers with none. Updatable.",
			},
			"status": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Provisioning status. Always `running` immediately after registration for both v1 methods.",
			},
			"management": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`workshop` or `external` — see the resource description; both v1 registration methods default to `workshop`, but `terraform destroy` never touches real infrastructure either way.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *ClusterResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *ClusterResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data ClusterResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	orgID := data.OrganizationID.ValueString()

	switch data.Method.ValueString() {
	case "local":
		missing := []string{}
		if data.ApiServerEndpoint.IsNull() || data.ApiServerEndpoint.ValueString() == "" {
			missing = append(missing, "api_server_endpoint")
		}
		if data.CertificateAuthorityData.IsNull() || data.CertificateAuthorityData.ValueString() == "" {
			missing = append(missing, "certificate_authority_data")
		}
		if data.ClientCertificateData.IsNull() || data.ClientCertificateData.ValueString() == "" {
			missing = append(missing, "client_certificate_data")
		}
		if data.ClientKeyData.IsNull() || data.ClientKeyData.ValueString() == "" {
			missing = append(missing, "client_key_data")
		}
		if data.KindClusterName.IsNull() || data.KindClusterName.ValueString() == "" {
			missing = append(missing, "kind_cluster_name")
		}
		if len(missing) > 0 {
			resp.Diagnostics.AddError("Missing required attributes", fmt.Sprintf(`method = "local" requires: %s`, strings.Join(missing, ", ")))
			return
		}

		apiResp, err := r.client.InfrastructuresControllerRegisterLocalClusterWithResponse(ctx, wsclient.RegisterLocalClusterDto{
			Name:                     data.Name.ValueString(),
			OrganizationId:           orgID,
			Description:              optionalString(data.Description),
			ApiServerEndpoint:        data.ApiServerEndpoint.ValueString(),
			CertificateAuthorityData: data.CertificateAuthorityData.ValueString(),
			ClientCertificateData:    data.ClientCertificateData.ValueString(),
			ClientKeyData:            data.ClientKeyData.ValueString(),
			KindClusterName:          data.KindClusterName.ValueString(),
		})
		if err != nil {
			resp.Diagnostics.AddError("Unable to register cluster", err.Error())
			return
		}
		if !isSuccess(apiResp.StatusCode()) || apiResp.JSON201 == nil {
			resp.Diagnostics.AddError("Unable to register cluster", httpError("register local cluster", apiResp.HTTPResponse, apiResp.Body))
			return
		}
		model, diags := clusterModelFromAPI(ctx, data, *apiResp.JSON201)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, model)...)

	case "private":
		apiResp, err := r.client.InfrastructuresControllerRegisterPrivateClusterWithResponse(ctx, wsclient.RegisterPrivateClusterDto{
			Name:              data.Name.ValueString(),
			OrganizationId:    orgID,
			Description:       optionalString(data.Description),
			KubernetesVersion: optionalString(data.KubernetesVersion),
			Distribution:      optionalString(data.Distribution),
			NodeCount:         optionalFloat32(data.NodeCount),
		})
		if err != nil {
			resp.Diagnostics.AddError("Unable to register cluster", err.Error())
			return
		}
		if !isSuccess(apiResp.StatusCode()) || apiResp.JSON201 == nil {
			resp.Diagnostics.AddError("Unable to register cluster", httpError("register private cluster", apiResp.HTTPResponse, apiResp.Body))
			return
		}
		model, diags := clusterModelFromAPI(ctx, data, *apiResp.JSON201)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, model)...)

	default:
		resp.Diagnostics.AddAttributeError(path.Root("method"), "Invalid method", `method must be one of "local" or "private"`)
	}
}

func (r *ClusterResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data ClusterResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.InfrastructuresControllerGetClusterWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read cluster", err.Error())
		return
	}
	if apiResp.StatusCode() == 404 {
		resp.State.RemoveResource(ctx)
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to read cluster", httpError("read cluster", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	model, diags := clusterModelFromAPI(ctx, data, *apiResp.JSON200)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *ClusterResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data ClusterResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tags, diags := tagsToAPI(ctx, data.Tags)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	runnerGroupID, diags := parseOptionalUUID("runner_group_id", data.RunnerGroupID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateDto := wsclient.UpdateClusterDto{
		Name:          optionalString(data.Name),
		Description:   optionalString(data.Description),
		Tags:          tags,
		RunnerGroupId: runnerGroupID,
		NodeCount:     optionalFloat32(data.NodeCount),
	}
	if !data.ClusterLifecycle.IsNull() && !data.ClusterLifecycle.IsUnknown() {
		lifecycle := wsclient.UpdateClusterDtoLifecycle(data.ClusterLifecycle.ValueString())
		updateDto.Lifecycle = &lifecycle
	}
	if !data.ScheduledDeletionAt.IsNull() && !data.ScheduledDeletionAt.IsUnknown() {
		updateDto.ScheduledDeletionAt = optionalString(data.ScheduledDeletionAt)
	}

	apiResp, err := r.client.InfrastructuresControllerUpdateClusterWithResponse(ctx, data.Id.ValueString(), updateDto)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update cluster", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unable to update cluster", httpError("update cluster", apiResp.HTTPResponse, apiResp.Body))
		return
	}

	model, diags := clusterModelFromAPI(ctx, data, *apiResp.JSON200)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *ClusterResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data ClusterResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.InfrastructuresControllerDeleteClusterWithResponse(ctx, data.Id.ValueString(), nil)
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete cluster", err.Error())
		return
	}
	if !isSuccess(apiResp.StatusCode()) && apiResp.StatusCode() != 404 {
		resp.Diagnostics.AddError("Unable to delete cluster", httpError("delete cluster", apiResp.HTTPResponse, apiResp.Body))
	}
}

// ImportState takes "<organization_id>/<id>". organization_id is recorded
// for completeness, but — see the resource's doc comment — only the
// provider's own configured organization actually governs Read/Update/Delete.
func (r *ClusterResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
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

// clusterModelFromAPI keeps the plan's write-only / input-only attributes
// (method, credentials, kind_cluster_name) and overlays the entity's own
// state from the API response.
func clusterModelFromAPI(ctx context.Context, plan ClusterResourceModel, c wsclient.ClusterResponseDto) (ClusterResourceModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	model := plan
	model.Id = types.StringValue(c.Id)
	model.Name = types.StringValue(c.Name)
	model.Description = stringValue(c.Description)
	model.ApiServerEndpoint = stringValue(c.ApiServerEndpoint)
	model.KubernetesVersion = types.StringValue(c.KubernetesVersion)
	model.NodeCount = types.Int64Value(int64(c.NodeCount))
	model.Status = types.StringValue(string(c.Status))
	model.ClusterLifecycle = types.StringValue(string(c.Lifecycle))
	if c.Management != nil {
		model.Management = types.StringValue(string(*c.Management))
	} else {
		model.Management = types.StringNull()
	}
	if c.RunnerGroupId != nil {
		model.RunnerGroupID = types.StringValue(*c.RunnerGroupId)
	} else {
		model.RunnerGroupID = types.StringNull()
	}
	if c.ScheduledDeletionAt != nil {
		model.ScheduledDeletionAt = types.StringValue(c.ScheduledDeletionAt.Format(time.RFC3339))
	} else {
		model.ScheduledDeletionAt = types.StringNull()
	}

	tags, tagsDiags := tagsFromAPI(ctx, c.Tags)
	diags.Append(tagsDiags...)
	model.Tags = tags

	// distribution isn't returned on ClusterResponseDto (it's folded into
	// `configuration.local_tool` server-side) — keep whatever was planned
	// rather than losing it on every refresh.
	return model, diags
}

// tagsToAPI converts a Terraform tags map into the `*map[string]any` shape
// UpdateClusterDto expects (oapi-codegen renders the backend's loosely-typed
// `Record<string, string>` as `any`-valued).
func tagsToAPI(ctx context.Context, v types.Map) (*map[string]any, diag.Diagnostics) {
	if v.IsNull() || v.IsUnknown() {
		return nil, nil
	}
	var strs map[string]string
	diags := v.ElementsAs(ctx, &strs, false)
	if diags.HasError() {
		return nil, diags
	}
	out := make(map[string]any, len(strs))
	for k, val := range strs {
		out[k] = val
	}
	return &out, diags
}

// tagsFromAPI is the inverse of tagsToAPI.
func tagsFromAPI(ctx context.Context, v *map[string]any) (types.Map, diag.Diagnostics) {
	if v == nil {
		return types.MapNull(types.StringType), nil
	}
	strs := make(map[string]string, len(*v))
	for k, val := range *v {
		if s, ok := val.(string); ok {
			strs[k] = s
		} else {
			strs[k] = fmt.Sprintf("%v", val)
		}
	}
	return types.MapValueFrom(ctx, types.StringType, strs)
}
