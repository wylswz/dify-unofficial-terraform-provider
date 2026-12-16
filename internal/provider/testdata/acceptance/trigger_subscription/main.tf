terraform {
  required_providers {
    dify = {
      source  = "wylswz/dify"
      version = "0.0.1"
    }
  }
}

provider "dify" {}

variable "provider_name" {
  type = string
}

variable "subscription_name" {
  type = string
}

variable "properties" {
  type      = map(string)
  sensitive = true
  default   = {}
}

data "dify_trigger_providers" "all" {}

resource "dify_trigger_subscription" "test" {
  provider_name   = var.provider_name
  name            = var.subscription_name
  credential_type = "unauthorized"
  properties      = var.properties
}

data "dify_trigger_provider" "selected" {
  provider_name = var.provider_name
  depends_on    = [dify_trigger_subscription.test]
}

output "trigger_provider_names" {
  value = [for p in data.dify_trigger_providers.all.trigger_providers : p.provider_name]
}

output "subscription_id" {
  value = dify_trigger_subscription.test.id
}

output "subscription_endpoint" {
  value = dify_trigger_subscription.test.endpoint
}

output "subscription_credential_type" {
  value = dify_trigger_subscription.test.credential_type
}

output "provider_event_names" {
  value = [for e in data.dify_trigger_provider.selected.events : e.name]
}

output "provider_subscription_ids" {
  value = [for s in data.dify_trigger_provider.selected.subscriptions : s.id]
}
