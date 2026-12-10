output "r2_bucket_name" {
  description = "Cloudflare R2 bucket created for SQLite snapshots."
  value       = cloudflare_r2_bucket.backups.name
}

output "r2_s3_endpoint" {
  description = "S3-compatible endpoint URL for PINGLANTERN_BACKUP_ENDPOINT."
  value       = "https://${var.cloudflare_account_id}.r2.cloudflarestorage.com"
}

output "dns_hostname" {
  description = "Managed DNS hostname (when existing_vps_ipv4 is set)."
  value       = length(cloudflare_record.pinglantern) > 0 ? cloudflare_record.pinglantern[0].hostname : null
}

output "vps_cloud_init" {
  description = "Rendered cloud-init user-data when enable_vps = true."
  value       = var.enable_vps ? module.vps[0].cloud_init_yaml : null
}
