variable "cloudflare_api_token" {
  description = "Cloudflare API token with Zone DNS Edit and R2 Storage Edit permissions."
  type        = string
  sensitive   = true
}

variable "cloudflare_account_id" {
  description = "Cloudflare account ID (used to provision the R2 SQLite backup bucket)."
  type        = string
}

variable "cloudflare_zone_id" {
  description = "Cloudflare Zone ID for your domain (e.g. rgw.app)."
  type        = string
}

variable "subdomain" {
  description = "Subdomain record to create for PingLantern (e.g. status -> status.rgw.app)."
  type        = string
  default     = "status"
}

variable "existing_vps_ipv4" {
  description = "Public IPv4 of your existing VPS (used when enable_vps = false)."
  type        = string
  default     = ""
}

variable "cloudflare_proxied" {
  description = "Whether traffic is proxied through Cloudflare (orange cloud)."
  type        = bool
  default     = true
}

variable "r2_bucket_name" {
  description = "Cloudflare R2 bucket name for PingLantern SQLite snapshots."
  type        = string
  default     = "pinglantern-backups"
}

variable "r2_location" {
  description = "Cloudflare R2 location hint (WNAM, ENAM, WEUR, EEUR, APAC)."
  type        = string
  default     = "ENAM"
}

variable "enable_vps" {
  description = "Set to true to provision a dedicated VPS via cloud-init; keep false to reuse an existing VPS."
  type        = bool
  default     = false
}

variable "vps_image_tag" {
  description = "Container image tag deployed when enable_vps = true."
  type        = string
  default     = "ghcr.io/jeanrgw/pinglantern:latest"
}
