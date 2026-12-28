# v1 covers only registering already-existing infrastructure (no cloud
# provisioning, no connect/import/adopt — see the resource's doc comment).

# A local `kind` cluster: endpoint and raw credentials are stored as-is.
resource "workshop_cluster" "local" {
  organization_id            = workshop_organization.example.id
  method                     = "local"
  name                       = "dev-kind"
  api_server_endpoint        = "https://127.0.0.1:6443"
  certificate_authority_data = var.kind_ca_data
  client_certificate_data    = var.kind_client_cert_data
  client_key_data            = var.kind_client_key_data
  kind_cluster_name          = "dev"
}

# A VPN-only cluster: no endpoint or credentials are stored here — they
# arrive later over the tunnel once a VPN connector is installed.
resource "workshop_cluster" "private" {
  organization_id    = workshop_organization.example.id
  method             = "private"
  name               = "on-prem-private"
  kubernetes_version = "v1.31.2"
  distribution       = "k3s"

  tags = {
    environment = "production"
  }
}
