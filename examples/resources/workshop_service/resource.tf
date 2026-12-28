resource "workshop_service" "example" {
  project_id        = workshop_project.example.id
  name              = "api"
  type              = "api"
  repository_url    = "https://github.com/acme/api"
  repository_branch = "main"

  # Deployment-config shorthand. Each of these is independently optional, but
  # setting any one sends the whole resources object to the API, replacing its
  # default (100m/128Mi request, 500m/512Mi limit) — set them together.
  port                    = 8080
  health_check_path       = "/health"
  resource_request_cpu    = "100m"
  resource_request_memory = "128Mi"
  resource_limit_cpu      = "500m"
  resource_limit_memory   = "512Mi"
}
