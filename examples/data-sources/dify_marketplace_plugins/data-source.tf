data "dify_marketplace_plugins" "openai" {
  query    = "openai"
  category = "model"
  limit    = 5
}

resource "dify_plugin_install" "openai" {
  plugin_unique_identifier = data.dify_marketplace_plugins.openai.plugins[0].identifier
}
