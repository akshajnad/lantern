# Lantern's cloud path (ADR-004, ADR-020):
#
#   kind OTel collector --OTLP--> Telemetry API --> Cloud Logging / Monitoring / Trace
#   Cloud Monitoring alert policy (PromQL) --> Pub/Sub --> Eventarc --> Cloud Run `lantern serve`
#   Cloud Run --(read-only)--> Logging / Monitoring / Trace APIs;  run record --> BigQuery
#
# Every resource here was cost-estimated and approved before the first apply
# (docs/CLOUD.md). Nothing here can write to the kind cluster.

data "google_project" "this" {}

locals {
  apis = [
    "artifactregistry.googleapis.com",
    "bigquery.googleapis.com",
    "billingbudgets.googleapis.com",
    "cloudresourcemanager.googleapis.com",
    "cloudtrace.googleapis.com",
    "eventarc.googleapis.com",
    "iam.googleapis.com",
    "iamcredentials.googleapis.com",
    "logging.googleapis.com",
    "monitoring.googleapis.com",
    "pubsub.googleapis.com",
    "run.googleapis.com",
    "secretmanager.googleapis.com",
    "serviceusage.googleapis.com",
    "sts.googleapis.com",
    "telemetry.googleapis.com",
  ]
  run_service = var.image != ""
}

resource "google_project_service" "apis" {
  for_each           = toset(local.apis)
  service            = each.value
  disable_on_destroy = false
}

# --- Images ---------------------------------------------------------------

resource "google_artifact_registry_repository" "lantern" {
  location      = var.region
  repository_id = "lantern"
  format        = "DOCKER"
  cleanup_policies {
    id     = "keep-5"
    action = "KEEP"
    most_recent_versions { keep_count = 5 }
  }
  cleanup_policies {
    id     = "delete-rest"
    action = "DELETE"
    condition { tag_state = "ANY" }
  }
  depends_on = [google_project_service.apis]
}

# --- Identities (least privilege) -----------------------------------------

# Cloud Run: reads telemetry, writes run records. No cluster credentials exist
# anywhere in GCP, so even a compromised service can't change the testbed.
resource "google_service_account" "run" {
  account_id   = "lantern-run"
  display_name = "Lantern investigator (Cloud Run, read-only telemetry)"
}

resource "google_project_iam_member" "run_read" {
  for_each = toset(["roles/logging.viewer", "roles/monitoring.viewer", "roles/cloudtrace.user", "roles/bigquery.jobUser"])
  project  = var.project_id
  role     = each.value
  member   = google_service_account.run.member
}

# The kind collector: may only write telemetry (Telemetry API for logs and
# traces; metricWriter for the Managed Prometheus exporter).
resource "google_service_account" "exporter" {
  account_id   = "lantern-exporter"
  display_name = "kind OTel collector (Telemetry API writer)"
}

resource "google_project_iam_member" "exporter" {
  for_each = toset(["roles/telemetry.writer", "roles/monitoring.metricWriter", "roles/serviceusage.serviceUsageConsumer"])
  project  = var.project_id
  role     = each.value
  member   = google_service_account.exporter.member
}

# Eventarc delivers as this identity; it may only invoke the service.
resource "google_service_account" "trigger" {
  account_id   = "lantern-trigger"
  display_name = "Eventarc -> Lantern"
}

resource "google_project_iam_member" "trigger_receiver" {
  project = var.project_id
  role    = "roles/eventarc.eventReceiver"
  member  = google_service_account.trigger.member
}

# --- Secrets ----------------------------------------------------------------

# The value is added out of band (`make cloud-secret`), so it never lands in
# Terraform state.
resource "google_secret_manager_secret" "llm" {
  secret_id = "openai-api-key"
  replication {
    auto {}
  }
  depends_on = [google_project_service.apis]
}

resource "google_secret_manager_secret_iam_member" "run_llm" {
  secret_id = google_secret_manager_secret.llm.id
  role      = "roles/secretmanager.secretAccessor"
  member    = google_service_account.run.member
}

# --- Run records --------------------------------------------------------------

resource "google_bigquery_dataset" "lantern" {
  dataset_id = "lantern"
  location   = "US"
  depends_on = [google_project_service.apis]
}

resource "google_bigquery_dataset_iam_member" "run_writer" {
  dataset_id = google_bigquery_dataset.lantern.dataset_id
  role       = "roles/bigquery.dataEditor"
  member     = google_service_account.run.member
}

resource "google_bigquery_table" "runs" {
  dataset_id          = google_bigquery_dataset.lantern.dataset_id
  table_id            = "runs"
  deletion_protection = false
  time_partitioning {
    type  = "DAY"
    field = "started_at"
  }
  schema = file("${path.module}/runs_schema.json")
}

# --- Alert path: Monitoring -> Pub/Sub -> Eventarc -> Cloud Run --------------

resource "google_pubsub_topic" "alerts" {
  name                       = "lantern-alerts"
  message_retention_duration = "86400s"
  depends_on                 = [google_project_service.apis]
}

resource "google_pubsub_topic_iam_member" "monitoring_publishes" {
  topic  = google_pubsub_topic.alerts.id
  role   = "roles/pubsub.publisher"
  member = "serviceAccount:service-${data.google_project.this.number}@gcp-sa-monitoring-notification.iam.gserviceaccount.com"
  # The notification service agent is created along with the first notification channel.
  depends_on = [google_monitoring_notification_channel.pubsub]
}

resource "google_monitoring_notification_channel" "pubsub" {
  display_name = "lantern-alerts (Pub/Sub)"
  type         = "pubsub"
  labels       = { topic = google_pubsub_topic.alerts.id }
}

resource "google_monitoring_alert_policy" "error_rate" {
  count        = var.alerts_enabled ? 1 : 0
  display_name = "ServiceErrorRateHigh"
  combiner     = "OR"
  conditions {
    display_name = "server error ratio > 5% (3m)"
    condition_prometheus_query_language {
      query               = var.error_rate_promql
      duration            = "60s"
      evaluation_interval = "30s"
    }
  }
  alert_strategy { auto_close = "1800s" }
  notification_channels = [google_monitoring_notification_channel.pubsub.id]
  documentation {
    content   = "Lantern investigates this automatically; the ranked causes land in BigQuery lantern.runs and the Cloud Run logs."
    mime_type = "text/markdown"
  }
}

resource "google_monitoring_alert_policy" "latency" {
  count        = var.alerts_enabled ? 1 : 0
  display_name = "ServiceLatencyP95High"
  combiner     = "OR"
  conditions {
    display_name = "server p95 > 500ms (2m)"
    condition_prometheus_query_language {
      query               = var.latency_promql
      duration            = "120s"
      evaluation_interval = "30s"
    }
  }
  alert_strategy { auto_close = "1800s" }
  notification_channels = [google_monitoring_notification_channel.pubsub.id]
}

# --- The investigator -------------------------------------------------------------

resource "google_cloud_run_v2_service" "lantern" {
  count               = local.run_service ? 1 : 0
  name                = "lantern"
  location            = var.region
  ingress             = "INGRESS_TRAFFIC_INTERNAL_ONLY" # Eventarc only; no public URL
  deletion_protection = false
  template {
    service_account                  = google_service_account.run.email
    timeout                          = "300s"
    max_instance_request_concurrency = 4
    scaling {
      min_instance_count = 0
      max_instance_count = 1
    }
    containers {
      image = var.image
      args  = ["serve"]
      resources {
        limits            = { cpu = "1", memory = "512Mi" }
        cpu_idle          = true
        startup_cpu_boost = true
      }
      env {
        name  = "LANTERN_BACKEND"
        value = "cloud"
      }
      env {
        name  = "GOOGLE_CLOUD_PROJECT"
        value = var.project_id
      }
      env {
        name  = "LANTERN_BQ_TABLE"
        value = "${var.project_id}.${google_bigquery_dataset.lantern.dataset_id}.${google_bigquery_table.runs.table_id}"
      }
      env {
        name  = "LANTERN_RANKER_MODEL"
        value = var.ranker_model
      }
      env {
        name  = "LANTERN_AUTONOMY"
        value = tostring(var.autonomy)
      }
      env {
        name  = "LANTERN_MAX_SPEND_USD"
        value = "5"
      }
      env {
        name = "OPENAI_API_KEY"
        value_source {
          secret_key_ref {
            secret  = google_secret_manager_secret.llm.secret_id
            version = "latest"
          }
        }
      }
    }
  }
  depends_on = [google_secret_manager_secret_iam_member.run_llm, google_project_service.apis]
}

resource "google_cloud_run_v2_service_iam_member" "trigger_invokes" {
  count    = local.run_service ? 1 : 0
  name     = google_cloud_run_v2_service.lantern[0].name
  location = var.region
  role     = "roles/run.invoker"
  member   = google_service_account.trigger.member
}

resource "google_eventarc_trigger" "alerts" {
  count    = local.run_service ? 1 : 0
  name     = "lantern-alerts"
  location = var.region
  matching_criteria {
    attribute = "type"
    value     = "google.cloud.pubsub.topic.v1.messagePublished"
  }
  transport {
    pubsub { topic = google_pubsub_topic.alerts.id }
  }
  destination {
    cloud_run_service {
      service = google_cloud_run_v2_service.lantern[0].name
      region  = var.region
      path    = "/alerts"
    }
  }
  service_account = google_service_account.trigger.email
  depends_on      = [google_project_iam_member.trigger_receiver, google_cloud_run_v2_service_iam_member.trigger_invokes]
}

# --- Spend guard -----------------------------------------------------------------

resource "google_billing_budget" "lantern" {
  count           = var.billing_account != "" ? 1 : 0
  billing_account = var.billing_account
  display_name    = "lantern"
  budget_filter { projects = ["projects/${data.google_project.this.number}"] }
  amount {
    specified_amount {
      currency_code = "USD"
      units         = tostring(var.budget_usd)
    }
  }
  threshold_rules { threshold_percent = 0.5 }
  threshold_rules { threshold_percent = 0.9 }
  threshold_rules { threshold_percent = 1.0 }
  depends_on = [google_project_service.apis]
}

# --- Keyless export from kind (Workload Identity Federation) -------------------
# The project's org policy forbids service-account keys (and they'd be a long-
# lived secret on a laptop anyway). The kind collectors instead present their
# own Kubernetes service-account tokens, which this pool exchanges for short-
# lived credentials that impersonate lantern-exporter. The cluster isn't
# reachable from the internet, so its public signing keys are uploaded inline;
# re-apply after recreating the cluster (`make cloud-wif`).

locals {
  wif = var.kind_jwks_file != ""
  exporter_k8s_subjects = [
    "system:serviceaccount:observability:otel-gateway-opentelemetry-collector",
    "system:serviceaccount:observability:otel-agent-opentelemetry-collector",
  ]
}

resource "google_iam_workload_identity_pool" "kind" {
  count                     = local.wif ? 1 : 0
  workload_identity_pool_id = "lantern-kind"
  display_name              = "lantern kind cluster"
  depends_on                = [google_project_service.apis]
}

resource "google_iam_workload_identity_pool_provider" "kind" {
  count                              = local.wif ? 1 : 0
  workload_identity_pool_id          = google_iam_workload_identity_pool.kind[0].workload_identity_pool_id
  workload_identity_pool_provider_id = "kind"
  display_name                       = "kind service accounts"
  attribute_mapping                  = { "google.subject" = "assertion.sub" }
  attribute_condition                = "assertion.sub in ${jsonencode(local.exporter_k8s_subjects)}"
  oidc {
    issuer_uri = var.kind_issuer
    jwks_json  = local.wif ? file(var.kind_jwks_file) : null
  }
}

resource "google_service_account_iam_member" "exporter_wif" {
  for_each           = local.wif ? toset(local.exporter_k8s_subjects) : toset([])
  service_account_id = google_service_account.exporter.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "principal://iam.googleapis.com/${google_iam_workload_identity_pool.kind[0].name}/subject/${each.value}"
}
