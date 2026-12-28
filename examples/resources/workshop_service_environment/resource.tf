resource "workshop_service_environment" "example" {
  service_id          = workshop_service.example.id
  environment_id      = workshop_environment.example.id
  auto_deploy_on_push = true
  auto_deploy_branch  = "main"
}
