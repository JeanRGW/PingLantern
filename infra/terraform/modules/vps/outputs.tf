output "cloud_init_yaml" {
  description = "Rendered cloud-init script to pass as user_data to any VPS provider."
  value       = local.rendered_cloud_init
}
