output "get_credentials" {
  description = "Adds the cluster to the kubeconfig; needs gcloud and gke-gcloud-auth-plugin."
  value       = "gcloud container clusters get-credentials ${google_container_cluster.main.name} --zone=${var.zone} --project=${var.project_id}"
}
