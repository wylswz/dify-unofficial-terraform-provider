data "dify_apps" "workflows" {
  mode = "workflow"
}

output "workflow_ids" {
  value = [for a in data.dify_apps.workflows.apps : a.id]
}
