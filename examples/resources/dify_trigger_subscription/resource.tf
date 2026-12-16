resource "dify_trigger_subscription" "lark_bot" {
  provider_name   = "langgenius/lark_trigger/lark_trigger"
  name            = "CE Release Bot"
  credential_type = "unauthorized"

  properties = {
    lark_app_id             = var.lark_app_id
    lark_app_secret         = var.lark_app_secret
    lark_verification_token = var.lark_verification_token
  }
}

output "lark_webhook_url" {
  value = dify_trigger_subscription.lark_bot.endpoint
}
