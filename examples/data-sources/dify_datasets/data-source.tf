data "dify_datasets" "all" {}

output "dataset_ids" {
  value = [for d in data.dify_datasets.all.datasets : d.id]
}
