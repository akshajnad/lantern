variable "project_id" {
  description = "GCP project that hosts Lantern's cloud path."
  type        = string
}

variable "region" {
  description = "Region for Cloud Run, Artifact Registry, Pub/Sub and Eventarc."
  type        = string
  default     = "us-central1"
}

variable "image" {
  description = "Lantern container image (pushed by `make cloud-image`). Empty skips the Cloud Run service and its trigger, so the rest can be created before the first push."
  type        = string
  default     = ""
}

variable "ranker_model" {
  description = "OpenAI model for the ranker role (model IDs are config, ADR-009)."
  type        = string
  default     = "gpt-6.1-terra"
}

variable "autonomy" {
  description = "Autonomy level on Cloud Run. Capped at 1 (suggest): the service has no cluster credentials, so it can't execute anything by construction."
  type        = number
  default     = 1
  validation {
    condition     = var.autonomy >= 0 && var.autonomy <= 1
    error_message = "Cloud Run has no write access to the cluster; autonomy must be 0 or 1."
  }
}

variable "alerts_enabled" {
  description = "Create the Cloud Monitoring alert policies. Turn off outside demo windows."
  type        = bool
  default     = true
}

# The same expressions as the local PrometheusRules (deploy/alerts/lantern-rules.yaml).
# The GMP exporter writes Prometheus-style names (traces_span_metrics_calls_total,
# ..._duration_milliseconds_bucket), so one PromQL works in both places. Checked
# against live Managed Prometheus data on 2026-11-29.
variable "error_rate_promql" {
  type    = string
  default = <<-EOT
    label_replace(
      sum by (service_name)(rate(traces_span_metrics_calls_total{k8s_namespace_name="boutique",span_kind="SPAN_KIND_SERVER",status_code="STATUS_CODE_ERROR"}[3m]))
      / sum by (service_name)(rate(traces_span_metrics_calls_total{k8s_namespace_name="boutique",span_kind="SPAN_KIND_SERVER"}[3m]))
    , "service", "$1", "service_name", "(.*)") > 0.05
  EOT
}

variable "latency_promql" {
  type    = string
  default = <<-EOT
    label_replace(
      histogram_quantile(0.95, sum by (service_name, le)(rate(traces_span_metrics_duration_milliseconds_bucket{k8s_namespace_name="boutique",span_kind="SPAN_KIND_SERVER"}[2m])))
    , "service", "$1", "service_name", "(.*)") > 500
  EOT
}

variable "billing_account" {
  description = "Billing account ID for the budget alert (optional; empty skips it)."
  type        = string
  default     = ""
}

variable "budget_usd" {
  description = "Monthly budget that emails the billing admins at 50/90/100%."
  type        = number
  default     = 10
}

variable "kind_jwks_file" {
  description = "Path to the kind cluster's service-account JWKS (kubectl get --raw /openid/v1/jwks). Enables keyless export via Workload Identity Federation; empty skips it."
  type        = string
  default     = ""
}

variable "kind_issuer" {
  description = "The kind cluster's service-account token issuer."
  type        = string
  default     = "https://kubernetes.default.svc.cluster.local"
}
