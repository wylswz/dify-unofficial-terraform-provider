resource "dify_app_env_variable" "api_key" {
  app_id      = dify_app.workflow.id
  name        = "EXTERNAL_API_KEY"
  value_type  = "secret"
  value       = var.external_api_key
  description = "API key injected into the workflow draft without hardcoding it in DSL YAML."
}

resource "dify_app_env_variable" "max_retries" {
  app_id      = dify_app.workflow.id
  name        = "MAX_RETRIES"
  value_type  = "number"
  value       = "3"
  description = "Maximum retry attempts."
}
