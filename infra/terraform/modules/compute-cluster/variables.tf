variable "name" {
  description = "Cluster name, and prefix for every resource this module creates."
  type        = string
}

variable "vpc_id" {
  description = "VPC the cluster's instances run in."
  type        = string
}

variable "subnet_ids" {
  description = "Subnets the autoscaling group launches instances into."
  type        = list(string)
}

variable "instance_type" {
  description = "EC2 instance type for container instances."
  type        = string
  default     = "t3a.medium"
}

variable "ami_id" {
  description = "AMI for container instances. null uses the latest ECS-optimized Amazon Linux 2023 AMI, resolved via SSM at apply time."
  type        = string
  default     = null
}

variable "key_name" {
  description = "EC2 key pair for SSH access to container instances. null disables SSH access entirely — prefer SSM Session Manager (already available via the AmazonEC2ContainerServiceforEC2Role-attached instance role's network access, no separate port to open) over a key pair."
  type        = string
  default     = null
}

variable "min_size" {
  description = "Autoscaling group minimum size."
  type        = number
  default     = 1
}

variable "max_size" {
  description = "Autoscaling group maximum size."
  type        = number
  default     = 3
}

variable "desired_capacity" {
  description = "Autoscaling group desired size."
  type        = number
  default     = 1
}

variable "target_capacity_percent" {
  description = "ECS managed scaling's target capacity utilization, as a percentage. 100 means the ASG only grows when every instance is already fully packed with tasks."
  type        = number
  default     = 100
}

variable "enable_fargate" {
  description = "Also register FARGATE and FARGATE_SPOT as capacity providers on this same cluster (ADR 0004's documented scale-up path), alongside the default EC2 capacity. Does not change the default capacity provider strategy — a task still lands on EC2 unless its own service explicitly asks for Fargate."
  type        = bool
  default     = false
}

variable "container_insights_enabled" {
  description = "Enable CloudWatch Container Insights (extra cost, extra visibility)."
  type        = bool
  default     = false
}

variable "tags" {
  description = "Tags applied to every resource this module creates."
  type        = map(string)
  default     = {}
}
