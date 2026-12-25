terraform {
  required_providers {
    dify = {
      source  = "wylswz/dify"
      version = "0.0.1"
    }
  }
}

provider "dify" {}

variable "app_name" {
  type = string
}

variable "dataset_name" {
  type = string
}

variable "str_value" {
  type    = string
  default = "hello-dify-1-21"
}

variable "num_value" {
  type    = string
  default = "42"
}

variable "secret_value" {
  type      = string
  sensitive = true
  default   = "sk-initial-secret-value"
}

variable "webapp_title" {
  type    = string
  default = "TF Acceptance WebApp"
}

variable "webapp_enabled" {
  type    = bool
  default = true
}

variable "webapp_show_steps" {
  type    = bool
  default = true
}

resource "dify_app" "test" {
  dsl_yaml            = file("${path.module}/workflow.yml")
  name                = var.app_name
  description         = "env and discovery acceptance test"
  service_api_enabled = true
}

resource "dify_app_webapp" "test" {
  app_id              = dify_app.test.id
  enabled             = var.webapp_enabled
  title               = var.webapp_title
  description         = "Managed by Terraform"
  default_language    = "en-US"
  show_workflow_steps = var.webapp_show_steps
}

resource "dify_app_env_variable" "greeting" {
  app_id      = dify_app.test.id
  name        = "GREETING"
  value_type  = "string"
  value       = var.str_value
  description = "Greeting message"
}

resource "dify_app_env_variable" "max_retries" {
  app_id      = dify_app.test.id
  name        = "MAX_RETRIES"
  value_type  = "number"
  value       = var.num_value
  description = "Retry limit"
}

resource "dify_app_env_variable" "api_secret" {
  app_id      = dify_app.test.id
  name        = "EXTERNAL_API_KEY"
  value_type  = "secret"
  value       = var.secret_value
  description = "Sensitive API key"
}

resource "dify_dataset" "test" {
  name               = var.dataset_name
  description        = "discovery acceptance test dataset"
  indexing_technique = "economy"
  permission         = "only_me"
}

data "dify_workspace" "current" {}

data "dify_workspaces" "all" {}

data "dify_apps" "matching" {
  mode       = "workflow"
  name       = var.app_name
  depends_on = [dify_app.test]
}

data "dify_datasets" "matching" {
  query      = var.dataset_name
  depends_on = [dify_dataset.test]
}

output "app_id" {
  value = dify_app.test.id
}

output "dataset_id" {
  value = dify_dataset.test.id
}

output "workspace_id" {
  value = data.dify_workspace.current.id
}

output "workspace_name" {
  value = data.dify_workspace.current.name
}

output "workspace_role" {
  value = data.dify_workspace.current.role
}

output "discovered_app_ids" {
  value = [for a in data.dify_apps.matching.apps : a.id]
}

output "discovered_dataset_ids" {
  value = [for d in data.dify_datasets.matching.datasets : d.id]
}

output "all_workspace_ids" {
  value = [for ws in data.dify_workspaces.all.workspaces : ws.id]
}

output "webapp_mode" {
  value = dify_app_webapp.test.mode
}

output "webapp_title" {
  value = dify_app_webapp.test.title
}

output "webapp_access_token" {
  value = dify_app_webapp.test.access_token
}
