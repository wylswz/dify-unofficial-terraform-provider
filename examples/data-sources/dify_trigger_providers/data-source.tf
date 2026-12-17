data "dify_trigger_providers" "all" {}

output "trigger_provider_names" {
  value = [for p in data.dify_trigger_providers.all.trigger_providers : p.provider_name]
}
