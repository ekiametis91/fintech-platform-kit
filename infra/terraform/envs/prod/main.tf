# prod: every protection sandbox/main.tf turns off is on here instead —
# deletion_protection, real final snapshots, real backup retention,
# multi_az, no force_destroy. If a module call here looks like
# sandbox's with the booleans flipped, that is exactly the intent: the
# same modules, the same contract, a deliberately different posture.

locals {
  name = "${var.project_name}-prod"
  tags = merge(var.tags, {
    Environment = "prod"
    ManagedBy   = "terraform"
  })
}

module "object_storage" {
  source = "../../modules/object-storage"

  name                      = "${local.name}-artifacts"
  force_destroy             = false
  kms_key_arn               = var.kms_key_arn
  lifecycle_expiration_days = null

  tags = local.tags
}

module "secrets_store" {
  source = "../../modules/secrets-store"

  name                     = local.name
  recovery_window_days     = 30
  kms_deletion_window_days = 30

  secrets = {
    "database-password" = { description = "Reserved for an application-level secret prod's services need; relational-db manages its own master password separately." }
  }

  tags = local.tags
}

module "distributed_cache" {
  source = "../../modules/distributed-cache"

  name                       = "${local.name}-cache"
  vpc_id                     = var.vpc_id
  subnet_ids                 = var.subnet_ids
  allowed_security_group_ids = [module.compute_cluster.instance_security_group_id]
  node_type                  = var.cache_node_type
  replica_count              = 1

  tags = local.tags
}

module "relational_db" {
  source = "../../modules/relational-db"

  name                       = "${local.name}-db"
  vpc_id                     = var.vpc_id
  subnet_ids                 = var.subnet_ids
  allowed_security_group_ids = [module.compute_cluster.instance_security_group_id]
  db_name                    = replace(var.project_name, "-", "_")

  instance_class          = var.db_instance_class
  allocated_storage       = var.db_allocated_storage
  max_allocated_storage   = var.db_max_allocated_storage
  multi_az                = true
  backup_retention_period = 14
  deletion_protection     = true
  skip_final_snapshot     = false
  apply_immediately       = false

  tags = local.tags
}

module "task_queue" {
  source = "../../modules/task-queue"

  name              = "${local.name}-orders"
  max_receive_count = 5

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
  instance_type              = var.search_index_instance_type
  instance_count             = var.search_index_instance_count
  volume_size_gb             = 50

  tags = local.tags
}

module "compute_cluster" {
  source = "../../modules/compute-cluster"

  name          = local.name
  vpc_id        = var.vpc_id
  subnet_ids    = var.subnet_ids
  instance_type = var.instance_type

  min_size         = var.min_size
  max_size         = var.max_size
  desired_capacity = var.desired_capacity

  container_insights_enabled = true
  enable_fargate             = var.enable_fargate

  tags = local.tags
}
