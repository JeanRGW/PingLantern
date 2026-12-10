# Provider-agnostic cloud-init bootstrap module for dedicated VPS deployments
# (works with Hetzner Cloud, DigitalOcean, AWS EC2, Oracle Cloud, etc.).

locals {
  rendered_cloud_init = templatefile("${path.module}/cloud-init.yaml.tftpl", {
    subdomain      = var.subdomain
    image_tag      = var.image_tag
    r2_bucket_name = var.r2_bucket_name
  })
}
