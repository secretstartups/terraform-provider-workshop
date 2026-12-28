data "workshop_project" "example" {
  id = "00000000-0000-0000-0000-000000000001"
}

output "project_organization_id" {
  value = data.workshop_project.example.organization_id
}
