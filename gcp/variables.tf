variable "project_id" {
  description = "The Google Cloud project to create the cluster in."
  type        = string
}

# Zonal, not regional: the GKE free tier pays the cluster fee of one zonal
# cluster per billing account, and a regional one runs nodes in 3 zones.
variable "zone" {
  description = "The zone of the cluster and its nodes."
  type        = string
  default     = "europe-west1-b"
}

# Spot VMs cost a fraction of the usual price, but Google can stop them at
# any moment; fine to try things on, not to keep data on.
variable "spot" {
  description = "Whether the nodes are Spot VMs."
  type        = bool
  default     = true
}

# Who may reach the cluster's API, like ssh to k0 (infra/).
variable "admin_ips" {
  description = "CIDRs allowed to reach the Kubernetes API, e.g. [\"203.0.113.7/32\"]."
  type        = list(string)

  validation {
    condition     = length(var.admin_ips) > 0 && alltrue([for cidr in var.admin_ips : can(cidrhost(cidr, 0))])
    error_message = "admin_ips must hold at least one CIDR, like 203.0.113.7/32."
  }
}
