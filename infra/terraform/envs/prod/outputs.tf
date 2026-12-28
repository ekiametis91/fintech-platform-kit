output "ecs_cluster_name" {
  value = module.compute_cluster.cluster_name
}

output "db_endpoint" {
  value = module.relational_db.endpoint
}

output "db_master_user_secret_arn" {
  value = module.relational_db.master_user_secret_arn
}

output "cache_endpoint" {
  value = module.distributed_cache.primary_endpoint_address
}

output "orders_queue_url" {
  value = module.task_queue.queue_url
}

output "event_bus_name" {
  value = module.event_bus.bus_name
}

output "artifacts_bucket" {
  value = module.object_storage.bucket_id
}

output "search_index_endpoint" {
  description = "Empty unless var.enable_search_index is true."
  value       = var.enable_search_index ? module.search_index[0].endpoint : ""
}
