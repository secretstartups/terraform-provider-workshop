# Connect an existing domain (verified by TXT record) — the safe default.
resource "workshop_domain" "connected" {
  organization_id = workshop_organization.example.id
  name            = "example.com"
  source          = "connect"
}

# Import one zone from a connected Cloudflare account.
resource "workshop_domain" "imported" {
  organization_id = workshop_organization.example.id
  name            = "example.org"
  source          = "import"
  zone_id         = "023e105f4ecef8ad9ca31a8372d0c353"
}

# ⚠️ WARNING — REAL MONEY: `terraform apply` on this resource purchases a
# real domain through a real registrar the instant it runs, with no dry-run.
# Through Cloudflare (provider_name = "cloudflare") it is explicitly
# non-refundable. `terraform destroy` only removes Workshop's record — it
# cannot cancel the purchase or get a refund. Do not copy this block into a
# non-test organization without reviewing the provider README's Open Items.
resource "workshop_domain" "registered" {
  organization_id = workshop_organization.example.id
  name            = "example.dev"
  source          = "register"
  provider_name   = "namecheap"
  years           = 1
  first_name      = "Jane"
  last_name       = "Doe"
  email           = "jane@example.com"
  address         = "123 Main St"
  city            = "New York"
  state_province  = "NY"
  postal_code     = "10001"
  country         = "US"
  phone           = "+1.2125551234"
}
