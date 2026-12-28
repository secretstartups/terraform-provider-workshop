# Releasing

This repo's CI (`.github/workflows/`) and `.goreleaser.yml` are fully wired
up, but three things are deliberately left for a human to do, on purpose —
they involve real credentials and a real registry submission, which no
agent working on this repo should generate or do unattended. Nothing below
has been done yet. This is the concrete, step-by-step version of the
[Open items](README.md#open-items) list.

## 1. Terraform provider: GPG signing key

The [release workflow](.github/workflows/release.yml) refuses to run (fails
fast with a clear error, before importing anything) if `GPG_PRIVATE_KEY` or
`PASSPHRASE` aren't set — so until this is done, pushing a `v*` tag will
fail the release job rather than silently publish an unsigned release.

1. Generate a dedicated signing key (don't reuse a personal key):
   ```shell
   gpg --full-generate-key
   # RSA and RSA, 4096 bits, no expiration (or a long one you'll remember to rotate)
   # Use an identity like "Workshop Provider Releases <releases@secretstartups.org>"
   ```
2. Export the private key and note the fingerprint:
   ```shell
   gpg --list-secret-keys --keyid-format=long
   gpg --armor --export-secret-keys <KEY_ID> > private.key
   ```
3. Add two repository secrets (Settings → Secrets and variables → Actions,
   on `secretstartups/terraform-provider-workshop`):
   - `GPG_PRIVATE_KEY` — contents of `private.key` above
   - `PASSPHRASE` — the key's passphrase
4. **Delete `private.key` from disk once it's in GitHub.** Don't commit it,
   don't leave it in shell history (`gpg --armor --export-secret-keys` output
   goes to a file above specifically to avoid that).
5. Upload the **public** key to the Terraform Registry account that owns the
   `secretstartups` namespace: registry.terraform.io → your account →
   Signing Keys → add the public key (`gpg --armor --export <KEY_ID>`).
6. Link this repo in the registry: registry.terraform.io → Publish → Provider
   → select `secretstartups/terraform-provider-workshop`. The registry reads
   releases via the GitHub release assets `goreleaser` produces (binaries,
   `SHA256SUMS`, `SHA256SUMS.sig`, `terraform-registry-manifest.json`) — no
   separate upload step once the repo is linked and a signed `v*` tag exists.
7. Cut the first real release: `git tag v0.1.0 && git push origin v0.1.0`.
   Watch the `Release` workflow; the registry picks up new tags automatically
   once linked.

## 2. Terraform provider: staging org + acceptance tests

The acceptance-test job in [test.yml](.github/workflows/test.yml) is gated
behind the `WORKSHOP_ACCEPTANCE_TESTS_ENABLED` repository **variable** (not a
secret) and, when enabled, reads three repository **secrets**. None of the
four exist yet, so the job is currently skipped on every run (not failing —
check the `test` job's `if:` condition in test.yml if you want to confirm).

1. Provision a dedicated staging Workshop organization — not a production
   one. The acceptance tests create and delete real projects, environments,
   services, domains (using `source = "connect"`/`"import"` only — never
   `"register"`, which spends real money), etc. inside it.
2. Create an API token for that organization (`workshop_api_token` or
   whatever the Workshop UI/API's own token-issuance flow is) with
   permissions to manage all the resource types this provider covers.
3. Add three repository secrets:
   - `WORKSHOP_API_URL` — the staging deployment's base API URL
   - `WORKSHOP_API_TOKEN` — the token from step 2
   - `WORKSHOP_ORGANIZATION_ID` — that staging organization's ID
4. Add one repository **variable**: `WORKSHOP_ACCEPTANCE_TESTS_ENABLED` = `true`.
5. Push to `main` or open a PR — the `test` job in test.yml will now run
   against both pinned Terraform CLI versions.

## 3. Pulumi: npm publishing (TypeScript SDK)

[pulumi-sdk.yml](.github/workflows/pulumi-sdk.yml) is scaffolding: it only
runs on manual `workflow_dispatch`, and its `publish-nodejs` job is gated
behind the `WORKSHOP_PULUMI_PUBLISH_ENABLED` repository variable, which
defaults to unset. Its publish step reads an `NPM_TOKEN` repository secret
that does not exist yet — until it does, flipping the variable to `true` and
dispatching the workflow will fail at `npm publish`'s own auth check, not
silently succeed.

1. Create (or get added to) an npm organization/account to publish
   `@pulumi/workshop` under — note this package name is shared namespace
   with the real Pulumi ecosystem (`@pulumi/*`); confirm with Pulumi whether
   this needs to go through their process rather than a plain `npm publish`
   before doing this for real.
2. Generate an npm **automation** access token (Account → Access Tokens →
   Generate New Token → Automation) scoped to that package/org.
3. Add it as the `NPM_TOKEN` repository secret.
4. Add the `WORKSHOP_PULUMI_PUBLISH_ENABLED` repository variable = `true`.
5. Dispatch the `Pulumi SDK` workflow manually from the Actions tab, with the
   ref set to the version tag you want to publish (the publish job derives
   the npm package version from `GITHUB_REF_NAME`, stripping a leading `v`).

## 4. Pulumi: registry submission + other language SDKs

Not started, and intentionally out of scope until TypeScript publishing
(step 3) is proven out:

- Python (PyPI), Go (a `sdk/go` module + git tag), and .NET (NuGet) SDKs are
  each the same `pulumi-tfgen-workshop <lang>` codegen step (see
  `make pulumi-sdk-nodejs` in the GNUmakefile for the TypeScript equivalent)
  plus that language's own publish tooling and credentials
  (`PYPI_TOKEN`/`twine`, a Go module proxy tag, `NUGET_API_KEY`/`dotnet nuget push`).
- Submitting the package to the [Pulumi Registry](https://www.pulumi.com/registry/)
  itself (so it shows up in `pulumi package add`/the registry UI, not just
  installable by SDK) is a separate PR against Pulumi's own registry repo,
  done once at least the TypeScript SDK is published to npm.

None of this has a target date; it's listed here so the next step is
unambiguous whenever someone picks it up.
