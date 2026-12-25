data "dify_workspaces" "all" {}

output "workspace_names" {
  value = [for ws in data.dify_workspaces.all.workspaces : ws.name]
}
