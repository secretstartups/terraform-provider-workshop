# Metadata only — there is no `value` attribute, and never will be through
# this data source. See the data source's doc comment.
data "workshop_secret" "example" {
  organization_id  = workshop_organization.example.id
  project_id       = workshop_project.example.id
  environment_name = "production"
  name             = "DATABASE_PASSWORD"
}

output "database_password_last_rotated" {
  value = data.workshop_secret.example.updated_at
}
