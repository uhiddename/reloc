# A GKE cluster to try reloc on, next to k0 (infra/). Provider versions:
# ~> allows minor updates and no major ones; the exact versions in use are
# in .terraform.lock.hcl, which is committed like go.sum.
terraform {
  required_version = ">= 1.10"

  # The state is in GitLab, like infra/'s, under its own name "gke". The
  # login is TF_HTTP_USERNAME and TF_HTTP_PASSWORD, see .envrc.example.
  backend "http" {
    address        = "https://gitlab.com/api/v4/projects/88742741/terraform/state/gke"
    lock_address   = "https://gitlab.com/api/v4/projects/88742741/terraform/state/gke/lock"
    unlock_address = "https://gitlab.com/api/v4/projects/88742741/terraform/state/gke/lock"
    lock_method    = "POST"
    unlock_method  = "DELETE"
    retry_wait_min = 5
  }

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 7.0"
    }
  }
}

# The provider reads the service account key from the file named by
# GOOGLE_APPLICATION_CREDENTIALS, see .envrc.example, so the key is never
# in a .tf file or in the state.
provider "google" {
  project = var.project_id
  zone    = var.zone
}
