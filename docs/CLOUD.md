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
| APIs enabled (16) | Terraform | $0 |
| Workload Identity pool `lantern-kind` + provider (keyless export from kind) | Terraform (`make cloud-wif`) | $0 |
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
2. Put `project_id`, `billing_account` and later `image` in `deploy/terraform/terraform.tfvars` (gitignored; see the example), so a bare apply never drops the budget or Cloud Run.
3. `make cloud-plan`: review. `make cloud-apply`: creates everything except Cloud Run and Eventarc. Run with `alerts_enabled = false` the first time: Cloud Monitoring rejects a PromQL policy whose metrics have no data yet.
4. `make cloud-secret`: adds the OpenAI key to Secret Manager.
5. `make cloud-wif`: uploads the kind cluster's service-account signing keys (public JWKS) to the Workload Identity pool. Re-run after recreating the cluster.
6. `make cloud-image`, then set `image` and `make cloud-apply`: adds Cloud Run and Eventarc.
7. Demo window: `make cloud-export-on`. Once metrics show up in Managed Prometheus, set `alerts_enabled = true` and apply. Then inject a fault (`bin/chaos inject ...`) and watch for the alert, the Cloud Run log and the `lantern.runs` row. Afterwards, `make cloud-export-off`. The alert policies can stay: with no data they never fire, and they are free until 2027-09-01.
8. Teardown: `make cloud-destroy`.

## Keyless export (no service-account keys)

New Google Cloud organizations enforce `iam.disableServiceAccountKeyCreation`, and a long-lived key on a laptop would be the most sensitive file in the repo anyway. The kind collectors authenticate with **Workload Identity Federation** instead:

- Each collector pod gets a projected Kubernetes service-account token whose audience is the pool provider.
- `credentials.json` (an `external_account` config, not a secret) tells Google's auth library to trade that token at STS. It then impersonates `lantern-exporter`, which can only write telemetry.
- The provider trusts the cluster's issuer, with its signing keys uploaded inline, so the laptop needs no public endpoint. An attribute condition admits exactly the two collector service accounts.

## Live demo record (2026-11-29)

These are the first live windows, kept here as they happened, failure included. Labels went to a scratch directory, not the dataset.

| Fault (ground truth) | Cloud alert | What Lantern returned | Notes |
|---|---|---|---|
| bad_rollout recommendationservice (22:49:45 UTC) | `ServiceLatencyP95High` frontend, p95 10 s | **No hypothesis** (Cloud Run build `d67dffb`) | The Cloud read adapter saw only 3 facts and no topology nodes, so every answer was rejected as an unknown service. Fixed (ADR-022). Replayed against the same live data with `LANTERN_CLOUD_NOW`: recommendationservice / bad_rollout at 0.72, citing the audit-log rollout. |
| bad_rollout checkoutservice (23:26:16 UTC) | `ServiceLatencyP95High` checkoutservice | **checkoutservice / bad_rollout, 0.55; suggested rollback of deployment/checkoutservice** (Cloud Run build `4c5a2be`) | Matches the label and its expected mitigation. First hypothesis at 33.5 s, final ranking at 38.5 s, $0.0031. Pub/Sub redelivered the alert, which was logged as a duplicate and wrote no row. |

A third attempt (`--target currencyservice`) never injected anything. It exposed a `chaos inject --target` bug, which is now fixed, and the injector reverted safely.

**Known gap:** time to the first hypothesis in the cloud is 30–60 s, against about 4 s in replay. Almost all of it is sequential Cloud Logging and Trace reads. That is the next thing to fix on this path.
