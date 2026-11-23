# The nodes run as their own service account with only the role GKE needs
# from them, not as the default compute one, which is an Editor of the
# whole project.
resource "google_service_account" "nodes" {
  account_id   = "gke-nodes"
  display_name = "GKE nodes"
}

resource "google_project_iam_member" "nodes" {
  project = var.project_id
  role    = "roles/container.defaultNodeServiceAccount"
  member  = "serviceAccount:${google_service_account.nodes.email}"
}

resource "google_container_cluster" "main" {
  name     = "reloc"
  location = var.zone

  # A cluster can't be made without a node pool, so it gets a default one
  # and drops it at once; the nodes are in google_container_node_pool.main,
  # which can change without recreating the cluster.
  remove_default_node_pool = true
  initial_node_count       = 1

  # a trial cluster: terraform destroy must work
  deletion_protection = false

  networking_mode = "VPC_NATIVE"
  ip_allocation_policy {}

  master_authorized_networks_config {
    dynamic "cidr_blocks" {
      for_each = var.admin_ips
      content {
        cidr_block = cidr_blocks.value
      }
    }
  }

  # Nothing extra: no Cloud Logging and Monitoring agents on the nodes, no
  # Google load balancers for Ingress, no autoscalers. The agents alone
  # would take much of an e2-small's memory.
  logging_service    = "none"
  monitoring_service = "none"
  addons_config {
    http_load_balancing {
      disabled = true
    }
    horizontal_pod_autoscaling {
      disabled = true
    }
  }

  release_channel {
    channel = "REGULAR"
  }
}

resource "google_container_node_pool" "main" {
  name       = "main"
  cluster    = google_container_cluster.main.id
  location   = var.zone
  node_count = 0

  management {
    auto_repair  = true
    auto_upgrade = true
  }

  node_config {
    # The smallest that is any use: GKE reserves about 1 CPU and a few
    # hundred MiB on shared-core machines, and an e2-micro (1 GB) is left
    # with almost nothing.
    machine_type = "e2-small"
    spot         = var.spot
    disk_type    = "pd-standard"
    disk_size_gb = 20
    image_type   = "COS_CONTAINERD"

    service_account = google_service_account.nodes.email
    # what the nodes may do is limited by the account's roles, not scopes
    oauth_scopes = ["https://www.googleapis.com/auth/cloud-platform"]

    shielded_instance_config {
      enable_secure_boot = true
    }
  }

  depends_on = [google_project_iam_member.nodes]
}
