# sandbox: an ephemeral environment. Every module call here follows the
# FinOps rule a sandbox needs and a real environment must not:
# force_destroy / skip_final_snapshot / deletion_protection=false
# everywhere, short retention everywhere, so `terraform destroy` always
# actually destroys everything, cleanly, on the first try — the one
# property an ephemeral environment exists to have.

locals {
  name = "${var.project_name}-${var.instance_name}"
  tags = merge(var.tags, {
    Environment = "sandbox"
    Instance    = var.instance_name
    ManagedBy   = "terraform"
  })
}

module "object_storage" {
  source = "../../modules/object-storage"

  name                      = "${local.name}-artifacts"
  force_destroy             = true
  lifecycle_expiration_days = 7
  tags                      = local.tags
}

module "secrets_store" {
  source = "../../modules/secrets-store"

  name                     = local.name
  recovery_window_days     = 0 # immediate deletion — sandbox only, see variable's own warning
  kms_deletion_window_days = 7

  secrets = {
    "database-password" = { description = "Not used directly: relational-db manages its own master password via Secrets Manager. Reserved for an application-level secret this sandbox's services need." }
  }

  tags = local.tags
}

module "distributed_cache" {
  source = "../../modules/distributed-cache"

  name                       = "${local.name}-cache"
  vpc_id                     = var.vpc_id
  subnet_ids                 = var.subnet_ids
  allowed_security_group_ids = [module.compute_cluster.instance_security_group_id]
  node_type                  = "cache.t4g.micro"
  replica_count              = 0

  tags = local.tags
}

module "relational_db" {
  source = "../../modules/relational-db"

  name                       = "${local.name}-db"
  vpc_id                     = var.vpc_id
  subnet_ids                 = var.subnet_ids
  allowed_security_group_ids = [module.compute_cluster.instance_security_group_id]
  db_name                    = replace(var.project_name, "-", "_")

  instance_class          = "db.t4g.micro"
  allocated_storage       = 20
  multi_az                = false
  backup_retention_period = 1
  deletion_protection     = false
  skip_final_snapshot     = true
  apply_immediately       = true

  tags = local.tags
}

module "task_queue" {
  source = "../../modules/task-queue"

  name                          = "${local.name}-orders"
  message_retention_seconds     = 3600
  dlq_message_retention_seconds = 86400

  tags = local.tags
}

module "event_bus" {
  source = "../../modules/event-bus"

  name = local.name
  tags = local.tags
}

module "search_index" {
  count  = var.enable_search_index ? 1 : 0
  source = "../../modules/search-index"

  name                       = "${local.name}-search"
  vpc_id                     = var.vpc_id
  subnet_ids                 = var.subnet_ids
  allowed_security_group_ids = [module.compute_cluster.instance_security_group_id]
  instance_type              = "t3.small.search"
  instance_count             = 1
  volume_size_gb             = 10

  tags = local.tags
}

module "compute_cluster" {
  source = "../../modules/compute-cluster"

  name          = local.name
  vpc_id        = var.vpc_id
  subnet_ids    = var.subnet_ids
  instance_type = "t3a.small"

  min_size         = 1
  max_size         = 2
  desired_capacity = 1

  container_insights_enabled = false
  enable_fargate             = false

  tags = local.tags
}
