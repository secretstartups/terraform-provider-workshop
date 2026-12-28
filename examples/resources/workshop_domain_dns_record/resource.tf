resource "workshop_domain_dns_record" "example" {
  organization_id = workshop_organization.example.id
  domain_id       = workshop_domain.connected.id
  type            = "A"
  host            = "@"
  value           = "203.0.113.10"
  ttl             = 300
}
