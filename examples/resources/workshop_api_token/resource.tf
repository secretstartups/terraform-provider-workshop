# API tokens are personal, not organization-scoped: the token is tied to
# whichever user the provider's own api_token authenticates as.
#
# The secret is returned exactly once, at create time, and can never be
# read back afterwards (not even via terraform import) — treat it like an
# AWS access key. Terraform cannot detect drift on the secret value itself.
resource "workshop_api_token" "ci" {
  name            = "ci-deploy-token"
  description     = "Used by the CI pipeline to trigger deploys"
  scopes          = ["projects.view", "services.deploy"]
  expires_in_days = 90
}

output "ci_token_secret" {
  value     = workshop_api_token.ci.secret
  sensitive = true
}
