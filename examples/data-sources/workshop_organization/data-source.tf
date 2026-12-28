data "workshop_organization" "example" {
  id = "00000000-0000-0000-0000-000000000000"
}

output "organization_name" {
  value = data.workshop_organization.example.name
}
