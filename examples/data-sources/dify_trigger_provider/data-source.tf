data "dify_trigger_provider" "lark" {
  provider_name = "langgenius/lark_trigger/lark_trigger"
}

output "lark_events" {
  value = [for e in data.dify_trigger_provider.lark.events : e.name]
}
