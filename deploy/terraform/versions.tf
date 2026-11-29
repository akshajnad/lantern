terraform {
  required_version = ">= 1.17"
  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 8.12" # verified latest 2026-11-28
    }
  }
}

provider "google" {
  project = var.project_id
  region  = var.region
  # Send the project as the quota project; billingbudgets rejects user ADC without one.
  user_project_override = true
  billing_project       = var.project_id
}
