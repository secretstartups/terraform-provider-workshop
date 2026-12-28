resource "workshop_environment" "example" {
  project_id        = workshop_project.example.id
  name              = "production"
  type              = "production"
  infrastructure_id = "00000000-0000-0000-0000-000000000001"
}
