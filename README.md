# terraform-provider-workshop

A [Terraform](https://www.terraform.io/) provider for the [Workshop](https://workshop.secretstartups.org)
DevOps platform: manage organizations, projects, environments (and, in later
releases, services, domains, teams, roles and infrastructure) as code.

A [Pulumi](https://www.pulumi.com/) provider is generated from this same
codebase via [pulumi-terraform-bridge](https://github.com/pulumi/pulumi-terraform-bridge)
(see [Pulumi support](#pulumi-support) below).

Status: **v1** — organizations, projects, environments, services, domains,
API tokens, teams, roles and cluster registration, plus organization/project/
secret data sources. See [Roadmap](#roadmap).

## Using the provider

An end-to-end example: an organization, a project, a production environment,
a service deployed into it, and a domain pointed at the whole thing.

```terraform
terraform {
  required_providers {
    workshop = {
      source = "secretstartups/workshop"
    }
  }
}

provider "workshop" {
  # Or set WORKSHOP_API_URL / WORKSHOP_API_TOKEN / WORKSHOP_ORGANIZATION_ID.
  endpoint        = "https://api.workshop.example.com"
  organization_id = "00000000-0000-0000-0000-000000000000"
}

resource "workshop_organization" "acme" {
  name = "Acme Corp"
}

resource "workshop_project" "web" {
  organization_id = workshop_organization.acme.id
  name             = "my-web-app"
}

resource "workshop_environment" "production" {
  project_id = workshop_project.web.id
  name       = "production"
  type       = "production"
}

resource "workshop_service" "api" {
  project_id        = workshop_project.web.id
  name              = "api"
  type              = "api"
  repository_url    = "https://github.com/acme/api"
  repository_branch = "main"

  # Deployment-config shorthand. Each field is independently optional, but
  # setting any one of the four resource_* fields sends the whole resources
  # object to the API, replacing its default (100m/128Mi request,
  # 500m/512Mi limit) — set them together.
  port                    = 8080
  health_check_path       = "/health"
  resource_request_cpu    = "100m"
  resource_request_memory = "128Mi"
  resource_limit_cpu      = "500m"
  resource_limit_memory   = "512Mi"
}

# Deploy the service into the production environment, auto-deploying on
# every push to main.
resource "workshop_service_environment" "api_production" {
  service_id          = workshop_service.api.id
  environment_id      = workshop_environment.production.id
  auto_deploy_on_push = true
  auto_deploy_branch  = "main"
}

# Connect an existing domain (verified by TXT record) — the safe default; see
# docs/resources/domain.md and the Open Items below before ever using
# source = "register", which spends real money.
resource "workshop_domain" "acme" {
  organization_id = workshop_organization.acme.id
  name            = "acme.example.com"
  source          = "connect"
}

resource "workshop_domain_dns_record" "api" {
  organization_id = workshop_organization.acme.id
  domain_id       = workshop_domain.acme.id
  type            = "A"
  host            = "api"
  value           = "203.0.113.10"
  ttl             = 300
}
```

Create a Workshop API token at **Settings → API Tokens** in the Workshop UI.

The `endpoint` is the deployment's origin (no `/api/v1` suffix — the
provider's generated client adds it itself; a trailing `/api/v1` on a
configured value is stripped for compatibility with other Workshop clients
that expect it there, such as [workshop-mcp](https://github.com/secretstartups/workshop-mcp)'s
`WORKSHOP_API_URL`).

See [docs/](docs/) for the full resource reference, generated from the
provider schema with [tfplugindocs](https://github.com/hashicorp/terraform-plugin-docs).

## Pulumi support

[`provider/`](provider/) bridges this same Terraform provider implementation
into a Pulumi provider via [pulumi-terraform-bridge](https://github.com/pulumi/pulumi-terraform-bridge)'s
`pkg/pf` package (for Plugin-Framework-based providers), so Pulumi gets the
same resources/data sources without a separate hand-written implementation.
It's a separate Go module (its own `go.mod`, with a `replace` back to this
repo) so that the bridge's large dependency tree doesn't weigh down the core
Terraform provider's build — it is **not** part of `go build ./...` or
`make default`/CI here.

**Status: locally generated and smoke-tested, not published anywhere.**
Only the TypeScript/Node.js SDK has been generated and exercised so far.
Python, Go and .NET SDK generation is the same `pulumi-tfgen-workshop`
codegen step repeated per language (`go run ./provider/cmd/pulumi-tfgen-workshop
<python|go|dotnet>`, run from the repo root) — left for release time per the
roadmap, since none of this is wired into CI or published to any registry yet
(see [Open items](#open-items)).

```shell
make pulumi-build        # builds provider/bin/{pulumi-resource,pulumi-tfgen}-workshop
make pulumi-schema       # regenerates provider/cmd/pulumi-resource-workshop/schema.json
make pulumi-sdk-nodejs   # regenerates sdk/nodejs/ from that schema
```

To try the generated SDK locally without installing anything to a real
Pulumi backend or account:

```shell
# Build the SDK and the provider plugin binary once:
make pulumi-sdk-nodejs
cd sdk/nodejs && npm install && npm run build

# A minimal program, e.g. index.ts in a new directory with a `"@pulumi/workshop":
# "file:../path/to/sdk/nodejs"` dependency and a Pulumi.yaml:
#   import * as workshop from "@pulumi/workshop";
#   new workshop.Organization("acme", { name: "Acme Corp" });

# Use a local, no-account Pulumi backend and put the built plugin on PATH:
pulumi login "file:///tmp/pulumi-local-backend"
pulumi stack init smoke
pulumi config set workshop:endpoint "http://localhost:3000/api/v1"
pulumi config set --secret workshop:apiToken "dummy"
PATH="$PWD/../../provider/bin:$PATH" pulumi preview
```

This has been verified to produce a clean plan (`+ 2 to create`, including a
`workshop:index:Organization`) with no panics or schema errors — the
bridge/schema/SDK chain works structurally end to end locally. It was not
run against a real Workshop backend or with `pulumi up`.

## Development

Requires Go (see `go.mod` for the version) and, for acceptance tests and
`terraform` smoke-testing, the Terraform CLI.

```shell
make build     # go build
make generate  # regenerate the API client (openapi/) and docs (docs/)
make lint      # golangci-lint
make test      # unit tests
make testacc   # acceptance tests — see below
```

### Regenerating the API client

The Go API client (`internal/client/client.gen.go`) is generated by
[oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) from
`openapi/openapi.filtered.json`, itself a tag-filtered subset of workshop-be's
OpenAPI document (organizations, projects, environments — see
`openapi/codegen.yaml` and `tools/tools.go`). To refresh it from a running
Workshop backend:

```shell
# In workshop-be:
npm run openapi:export -- /path/to/terraform-provider-workshop/openapi/openapi.full.json --base-url=http://localhost:3000

# Then, in this repo, re-filter to the tags this provider covers and regenerate:
# (see openapi/openapi.filtered.json's generation — currently a manual filtering
# step; scripting this is tracked in the Roadmap)
make generate
```

A resource's fields only come through typed (rather than as an opaque byte
blob the provider would have to hand-parse) when the corresponding
workshop-be controller method declares `@ApiResponse({ status, type })` for
every response it returns — see `projects.controller.ts` /
`environments.controller.ts` / `organizations.controller.ts` for the pattern.
Adding a new resource to this provider usually means checking that its
controller does this first.

### API compatibility

workshop-be does not publish a versioning scheme for its API: the OpenAPI
document's own `info.version` field is a static `"1.0"` that does not change
as the API evolves, so it can't be used to pin compatibility. The only
reliable reference point is the workshop-be git commit the OpenAPI document
was exported from.

| terraform-provider-workshop | generated from workshop-be commit | date |
| --- | --- | --- |
| unreleased (main) | `e934bea39dc7f0f5ae6a7338cbef1877451908d6` | 2026-12-28 |

To keep this current: whenever workshop-be's API surface changes for a
resource this provider models, re-run the `npm run openapi:export` /
`make generate` steps above against workshop-be's new HEAD, and update this
table with the new commit hash and date (and a new provider version row,
once releases exist).

### Acceptance tests

Acceptance tests run real create/read/update/delete/import cycles against a
live Workshop deployment — never mocks:

```shell
TF_ACC=1 \
WORKSHOP_API_URL=https://staging.workshop.example.com \
WORKSHOP_API_TOKEN=... \
WORKSHOP_ORGANIZATION_ID=... \
make testacc
```

**This needs a dedicated staging Workshop organization**, not a production
one — the tests create and delete real projects and environments in it. See
[Open items](#open-items) below.

### Manual smoke test

```shell
go build -o terraform-provider-workshop .
```

then a `~/.terraformrc` (or `TF_CLI_CONFIG_FILE`) with:

```hcl
provider_installation {
  dev_overrides {
    "secretstartups/workshop" = "/path/to/this/repo"
  }
  direct {}
}
```

`terraform plan`/`apply` against a `.tf` file using the provider will then
use the locally built binary instead of a published release.

## Roadmap

Done:

- `workshop_organization`, `workshop_project`, `workshop_environment`
- `workshop_service`, `workshop_service_environment`, `workshop_service_variable`
- `workshop_domain`, `workshop_domain_dns_record`
- `workshop_api_token`, `workshop_team` (+ `workshop_team_member`), `workshop_role`
- `workshop_cluster` (register-local and register-private only — see Open
  items for what's deliberately not covered yet)
- Data sources: `workshop_organization`, `workshop_project`, `workshop_secret`
  (metadata/reference only — `workshop_secret` has no `value` attribute and
  never will)
- Pulumi provider via pulumi-terraform-bridge (see [Pulumi support](#pulumi-support))
  — generated and smoke-tested locally for TypeScript only; not published
- CI/release scaffolding for both registries: the release workflow fails
  fast (rather than publishing unsigned) without signing secrets, the
  acceptance-test job is correctly gated and skips until a staging org
  exists, and a dormant `pulumi-sdk.yml` workflow is ready for npm
  publishing once its own secret is added. See [RELEASING.md](RELEASING.md)
  for exactly what's left and who needs to do it — three things
  (a staging Workshop org + token, a GPG signing key, and the actual
  registry submissions) are deliberately left for a human, not automated.

Planned, roughly in order:

- `workshop_cluster`: `clusters/import` (connect/adopt an existing
  AWS/DigitalOcean/kubeconfig cluster) and `clusters/self-register`, once
  their backend response types are proper DTO classes (see Open items);
  `POST clusters` (real cloud/self-managed provisioning, a genuinely async
  runner-job pipeline) as a separate, bigger effort
- Generated Python/Go/.NET Pulumi SDKs (same codegen step as TypeScript,
  repeated per language — deferred to release time)
- Actually cutting a signed Terraform Registry release and a published npm
  package, once the prerequisites in [RELEASING.md](RELEASING.md) are done
- Pulumi Registry submission (after the npm package is published)

Helm charts, Ansible roles, library packages, runbooks and workflows are
explicitly out of scope until the above is stable.

## Open items

- **A dedicated staging Workshop organization and API token** are needed for
  CI acceptance tests; none exists yet. Concrete steps: [RELEASING.md §2](RELEASING.md#2-terraform-provider-staging-org--acceptance-tests).
- **A GPG key** for signing releases must be generated and its public key
  uploaded to the Terraform Registry's `secretstartups` namespace before
  `goreleaser`-driven releases can publish there. The release workflow
  already fails fast rather than publishing unsigned without it. Concrete
  steps: [RELEASING.md §1](RELEASING.md#1-terraform-provider-gpg-signing-key).
- **Publishing the Pulumi package** needs its own decision/setup, deferred
  alongside the above: an npm account + token (TypeScript — the dormant
  `pulumi-sdk.yml` workflow is ready once `NPM_TOKEN` is added, see
  [RELEASING.md §3](RELEASING.md#3-pulumi-npm-publishing-typescript-sdk)),
  PyPI/NuGet/Go module publishing for the other languages, and a Pulumi
  Registry submission ([RELEASING.md §4](RELEASING.md#4-pulumi-registry-submission--other-language-sdks))
  — none of which exist yet. `provider/` and `sdk/nodejs/` are
  local-only today (see [Pulumi support](#pulumi-support)); nothing has been
  published to any package registry.
- **Whether `POST /organizations` is meant for general self-service use**
  (vs. an admin/internal-only path) is unconfirmed — this affects whether
  `workshop_organization` ships with full create/delete in its current form.
- `PATCH /organizations/:id` returns TypeORM's `UpdateResult`, not the
  updated organization (`organizations.service.ts`'s `update()` returns
  `this.orgRepo.update(...)` directly, unlike projects/environments, which
  return the full updated entity) — `workshop_organization`'s `Update`
  works around this with a follow-up `Read`, but the underlying backend
  endpoint is arguably worth fixing to match the other two.
- **`workshop_domain` purchases real money when `source = "register"`.**
  `POST /organizations/:orgId/domains/register` buys a real domain through a
  real registrar — Workshop's own Namecheap account, or the organization's
  own connected Cloudflare account — and for Cloudflare the purchase is
  explicitly non-refundable (`domains.service.ts`'s `registerDomain`/
  `registerWithCloudflare`, which requires repeating the domain name as
  `confirm` for exactly this reason). This provider does not add any extra
  safety rail beyond passing the request straight through: running
  `terraform apply` on a `workshop_domain` resource with `source =
  "register"` against real credentials spends real money, with no dry-run.
  Treat it like any other spend-triggering resource (billing alerts, a
  review step, or simply not using `source = "register"` outside of a
  controlled, intentional purchase). `terraform destroy` on a registered
  domain only removes Workshop's record of it (`DELETE /domains/:id` →
  `removeDomain`) — it does not and cannot cancel the purchase or get a
  refund from the registrar. Neither this milestone's acceptance tests nor
  its manual smoke test exercise `source = "register"`; both use `source =
  "connect"` (or `"import"`), which touch no money.
- **`workshop_service`'s full deployment config (replicas, ingress,
  autoscaling, raw `envVars`) is still not modeled.** The
  port/healthCheckPath/resources *shorthand* is (`port`,
  `health_check_path`, `resource_request_cpu`, `resource_request_memory`,
  `resource_limit_cpu`, `resource_limit_memory` on `workshop_service`) — an
  earlier milestone found that `PATCH /services/:id` silently dropped these
  on update (`services.service.ts`'s `update()` did a plain `Object.assign`
  and skipped the translation `buildBaseConfig()` performs on `create()`);
  that backend bug is now fixed (`update()` shares `buildBaseConfig()`,
  merging the shorthand onto the existing config instead of a fresh
  default), so the shorthand is fully supported here. The real per-field
  route for everything else is `PATCH /services/:id/config`
  (`updateDeploymentConfig`, a full `DeploymentConfigDto` replace), which
  looks like the right shape for a dedicated `workshop_service_config`
  resource (or a `deployment_config` block on `workshop_service` backed by
  that endpoint specifically).
- **`workshop_service_variable`'s `description` cannot be read back.**
  `GET /services/:id/variables/defaults/:name/value` returns only
  `{name, value}` — `description` is accepted by `PUT
  .../defaults/:name` (`SetVariableDto`) but never returned by any GET
  route. The resource keeps whatever `description` was last set in
  Terraform state rather than refreshing it, so drift in the description
  alone (edited directly in the Workshop UI, say) will not be detected.
- **`DomainsController`'s `{success, data}` envelope.** Every route on this
  controller answers `{success: boolean, data: ...}` rather than the bare
  resource, unlike organizations/projects/environments/services. The
  typing fix in this milestone added small envelope DTOs
  (`domains/dto/domain-response.dto.ts`) so the generated OpenAPI document
  — and so the Go client — carry the envelope's real shape; the resource
  implementations unwrap `.Data` themselves. No backend behavior changed.
- **`workshop_api_token`'s `secret` cannot be read back, ever.** Like an AWS
  access key, `POST users/me/api-tokens` returns the raw secret exactly
  once; no GET route (list or otherwise) returns it again. The resource
  carries the secret forward from prior state rather than refreshing it,
  and `terraform import` can never populate it at all — an imported
  token's `secret` stays null until the resource is tainted and re-created.
  There is also no update route: every attribute is `RequiresReplace`.
- **`Team.name` is globally unique, not just within the organization.**
  `teams.service.ts`'s `create()` enforces this at the database level
  (not scoped by `organizationId`) — a quirk of the schema, not something
  this provider works around. Two organizations cannot both have a team
  named e.g. `"platform"`.
- **`workshop_team_member` only models the direct-add flow**
  (`POST teams/:orgId/:teamId/members` with a known `userId`). Inviting
  someone by email who is not yet an organization member is a materially
  different, asynchronous flow backed by a separate `TeamInvitation`
  entity (pending/accepted/declined/revoked, token-based) that never
  becomes a `TeamMember` row until accepted — it is out of scope here.
  There is also no single-binding GET for a team member; `Read()` lists
  all of a team's members and scans for the one with a matching ID, the
  same pattern `workshop_service_environment` already uses.
- **`workshop_role` is a full CRUD resource, not a read-only data source.**
  The `Role` entity's `isSystemRole` column is hardcoded `false`
  everywhere a role is created (`create()`, `createDefaultRoles()`,
  `duplicate()` in `roles.service.ts`) — there is no code path that ever
  sets it `true`. The real fixed/non-deletable roles are a separate
  concept entirely: the `SystemRole` enum (`OWNER`/`ADMIN` only), stored
  directly on `OrganizationMember`/`TeamMember` and never exposed through
  `/organizations/:organizationId/roles` at all. Every role reachable
  through this API is, in practice, an equally mutable custom role, so
  full CRUD is the correct shape. `GET .../roles/templates` (a static,
  unparameterized catalog) is deliberately not modeled. Deleting a role
  still assigned to a member is rejected by the API (`RoleUsageDto.
  canDelete == false`); `workshop_role`'s `Delete()` surfaces that as a
  normal Terraform error rather than silently ignoring it.
- **`workshop_cluster`'s `organization_id` only matters on create.** `GET`,
  `PATCH` and `DELETE /infrastructures/clusters/:id` take no organization
  parameter at all — no path segment, no query param — unlike every other
  resource in this provider; they trust the request's `x-organization-id`
  header alone (infrastructures.controller.ts's
  `getCluster`/`updateCluster`/`deleteCluster` → `req.organizationId`).
  This resource's own `organization_id` attribute is only sent in the body
  on create (both `RegisterLocalClusterDto` and `RegisterPrivateClusterDto`
  require it there); `Read`/`Update`/`Delete` rely entirely on the
  provider's own configured `organization_id`/`WORKSHOP_ORGANIZATION_ID`.
  Managing clusters across more than one organization from a single
  provider block will not work correctly for this resource type — each
  organization needs its own provider configuration (Terraform's `alias`
  mechanism).
- **`workshop_cluster` v1 covers only `register-local` and
  `register-private`**, the two synchronous registration routes — both
  insert the row `status: "running"` immediately (confirmed by reading
  `infrastructures.service.ts`), so no create-time waiter was needed.
  Deliberately deferred:
  - `POST /infrastructures/clusters` (real cloud/self-managed provisioning)
    is a genuinely async runner-job pipeline
    (`pending_approval`/`creating`/`running`/`error`, with `retry`/`resync`)
    — a different kind of resource, not a bigger version of this one.
  - `clusters/import` (connect/adopt an existing AWS/DigitalOcean/kubeconfig
    cluster) and `clusters/self-register` (token-exchange, called by the
    cluster's own agent, not by Terraform) both generate a bare
    `{"type": "object"}` response in the OpenAPI document — their result
    types (`ClusterImportResult`, `ClusterSelfRegisterResult`) are plain TS
    interfaces, not DTO classes, so fixing this needs new backend DTO
    classes, not just an `@ApiResponse` decorator. Flagged, not fixed.
  - `clusters/:id/adopt` (bring an imported cluster under Workshop's
    Terraform state) is its own async drift-check/plan flow.
- **`workshop_cluster`'s `management` defaults to `workshop`, not
  `external`, for both v1 registration methods** — neither
  `registerLocalCluster()` nor `registerPrivateCluster()` sets the
  `management` column explicitly, so it takes the TypeORM default
  (`InfrastructureManagement.WORKSHOP`). This does not mean `terraform
  destroy` runs real infrastructure teardown: `deleteCluster()`
  special-cases `provider === 'local'` (both methods set this) to skip the
  Terraform-destroy/runner-webhook path entirely and just delete the row
  after cleaning up Workshop-side bindings — a different code path than
  `workshop_domain`/`workshop_team`'s `management: external` semantics, but
  the same practical result: no real cluster is ever touched.
- **`workshop_secret` has no `value` attribute, by construction.**
  `SecretResponseDto` (what `GET /secrets/:name` and `GET /secrets` return)
  has no `value` field at all — only `GET /secrets/:name/value`
  (`SecretWithValueDto`, gated behind `Action.Manage` and audited as
  `READ_SECRET`) does, and this data source never calls that route. A
  secret's real value cannot end up in Terraform state through this data
  source.
