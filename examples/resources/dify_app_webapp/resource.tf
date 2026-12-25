resource "dify_app_webapp" "example" {
  app_id              = dify_app.example.id
  enabled             = true
  title               = "Support Assistant"
  description         = "Ask questions about our product documentation."
  default_language    = "en-US"
  show_workflow_steps = false
}

output "webapp_url" {
  value = dify_app_webapp.example.url
}
