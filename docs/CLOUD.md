# Cloud path (Phase 3)

```
kind (laptop) ── OTel collector ──OTLP──> Telemetry API ─> Cloud Logging / Cloud Trace
                                └─GMP exporter────────────> Managed Prometheus
Cloud Monitoring alert policy (PromQL) ─> Pub/Sub ─> Eventarc ─> Cloud Run `lantern serve`
Cloud Run ──read-only──> Logging / Monitoring / Trace APIs;  run record ─> BigQuery lantern.runs
```

Design notes: [ADR-004](DECISIONS.md), [ADR-020](DECISIONS.md). Terraform: `deploy/terraform/`.

## Resources and cost

Estimated 2026-11-28 from cloud.google.com/stackdriver/pricing and the product pricing pages, for this project's volumes. "Demo window" means `make cloud-export-on` is running.

| Resource | Created by | Expected cost |
|---|---|---|
| APIs enabled (12) | Terraform | $0 |
| Artifact Registry repo `lantern` (1 image ≈ 30 MB, keep 5) | Terraform | $0 (0.5 GB free) |
| Service accounts ×3 + IAM bindings | Terraform | $0 |
| Secret Manager `openai-api-key` | Terraform (value: `make cloud-secret`) | $0 (6 versions / 10k accesses free) |
| BigQuery dataset `lantern`, table `runs` | Terraform | $0 (10 GB storage / 1 TB query free; streaming inserts ≈ $0.01 per 200 MB) |
| Pub/Sub topic `lantern-alerts` | Terraform | $0 (10 GiB/month free) |
| Monitoring notification channel + 2 PromQL alert policies | Terraform | $0 until 2027-09-01, then $0.35/month per metric reference (about $1.05/month for these two; delete with `alerts_enabled=false`) |
| Cloud Run `lantern` (1 vCPU, 512 MiB, min 0 / max 1) | Terraform (needs `IMAGE`) | $0 (free tier: 180k vCPU-s per month; an investigation is about 10 s) |
| Eventarc Pub/Sub trigger | Terraform (needs `IMAGE`) | $0 |
| Managed Prometheus samples (about 2,000 series at 30 s) | export, demo window | about $0.35/day while on ($0.06 per 1M samples) |
| Cloud Logging (boutique logs + audit log, about 60 MB/hour) | export, demo window | $0 (50 GiB/month free) |
| Cloud Trace (tail-sampled, about 0.2M spans/hour) | export, demo window | $0 up to 2.5M spans/month, then $0.20 per 1M |
| LLM calls from Cloud Run | per investigation | about $0.01 (gpt-6.1-terra at $1/$5 per 1M; estimated from Gemini-measured token counts) |
| **Total** | | **under $1 for a few demo windows**, plus about $1/month for alert policies after Sept 2027 |

Optional: `billing_account` creates a $10 budget that emails the billing admins at 50/90/100%.

## Steps (each needs owner approval)

1. `gcloud auth login && gcloud auth application-default login` (owner, interactive).
2. `make cloud-plan`: review. `make cloud-apply`: creates everything except Cloud Run and Eventarc.
3. `make cloud-secret`: adds the OpenAI key to Secret Manager.
4. Exporter key, created by the owner, never committed:
   `gcloud iam service-accounts keys create .cache/gcp/exporter.sa-key.json --iam-account lantern-exporter@$GCP_PROJECT.iam.gserviceaccount.com`
5. `make cloud-image`, then `make cloud-apply IMAGE=<printed ref>`: adds Cloud Run and Eventarc.
6. Demo window: `make cloud-export-on`, inject a fault (`bin/chaos inject ...`), and watch for the alert, the Cloud Run log and the `lantern.runs` row. Then `make cloud-export-off`.
7. Teardown: `make cloud-destroy`. Also delete the exporter key: `gcloud iam service-accounts keys list/delete`.
