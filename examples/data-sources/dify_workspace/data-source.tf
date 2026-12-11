data "dify_workspace" "current" {}

output "workspace_name" {
  value = data.dify_workspace.current.name
}
