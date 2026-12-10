# 1. Cloudflare R2 bucket for consistent SQLite VACUUM INTO snapshots
resource "cloudflare_r2_bucket" "backups" {
  account_id = var.cloudflare_account_id
  name       = var.r2_bucket_name
  location   = var.r2_location
}

# 2. Optional dedicated VPS bootstrap template (cloud-init)
# Keep enable_vps = false when deploying PingLantern on an existing shared VPS behind Caddy/Nginx.
module "vps" {
  count  = var.enable_vps ? 1 : 0
  source = "./modules/vps"

  subdomain      = var.subdomain
  image_tag      = var.vps_image_tag
  r2_bucket_name = cloudflare_r2_bucket.backups.name
}

# 3. Cloudflare DNS record pointing to your existing VPS (or dedicated VPS)
resource "cloudflare_record" "pinglantern" {
  count   = var.existing_vps_ipv4 != "" ? 1 : 0
  zone_id = var.cloudflare_zone_id
  name    = var.subdomain
  type    = "A"
  content = var.existing_vps_ipv4
  proxied = var.cloudflare_proxied
  ttl     = var.cloudflare_proxied ? 1 : 300
  comment = "Managed by Terraform for PingLantern"
}
