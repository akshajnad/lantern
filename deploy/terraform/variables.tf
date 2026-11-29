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
  description = "Gemini model for the ranker role (model IDs are config, ADR-009)."
  type        = string
  default     = "gemini-3.8-flash"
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

# PromQL over metrics the kind collector exports through the Telemetry API.
# OTLP keeps original (dotted) names, so they're quoted UTF-8 selectors.
# Validated against live data in the first demo window (see docs/CLOUD.md).
variable "error_rate_promql" {
  type    = string
  default = <<-EOT
    sum by (service_name)(rate({"traces.span.metrics.calls", k8s_namespace_name="boutique", span_kind="SPAN_KIND_SERVER", status_code="STATUS_CODE_ERROR"}[3m]))
    / sum by (service_name)(rate({"traces.span.metrics.calls", k8s_namespace_name="boutique", span_kind="SPAN_KIND_SERVER"}[3m])) > 0.05
  EOT
}

variable "latency_promql" {
  type    = string
  default = <<-EOT
    histogram_quantile(0.95, sum by (service_name, le)(rate({"traces.span.metrics.duration", k8s_namespace_name="boutique", span_kind="SPAN_KIND_SERVER"}[2m]))) > 500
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
