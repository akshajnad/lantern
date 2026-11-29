output "image_repo" {
  value = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.lantern.repository_id}"
}
output "exporter_service_account" {
  value = google_service_account.exporter.email
}
output "alerts_topic" {
  value = google_pubsub_topic.alerts.id
}
output "runs_table" {
  value = "${var.project_id}.${google_bigquery_dataset.lantern.dataset_id}.${google_bigquery_table.runs.table_id}"
}

output "wif_provider" {
  description = "Workload Identity provider the kind collectors exchange tokens with (token audience is //iam.googleapis.com/<this>)."
  value       = local.wif ? google_iam_workload_identity_pool_provider.kind[0].name : ""
}
