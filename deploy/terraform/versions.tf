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
}
