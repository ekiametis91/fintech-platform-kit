output "cluster_id" {
  description = "The ECS cluster's id."
  value       = aws_ecs_cluster.this.id
}

output "cluster_name" {
  description = "The ECS cluster's name, for a task definition or service to reference."
  value       = aws_ecs_cluster.this.name
}

output "capacity_provider_name" {
  description = "The EC2 capacity provider's name — the one a service's default_capacity_provider_strategy should name unless it specifically wants Fargate."
  value       = aws_ecs_capacity_provider.ec2.name
}

output "instance_security_group_id" {
  description = "The container instances' security group — grant it ingress on another module's security group (e.g. relational-db's or distributed-cache's allowed_security_group_ids) to let a task reach that resource."
  value       = aws_security_group.instances.id
}

output "ecs_instance_role_arn" {
  description = "The container instances' IAM role — a task's own execution/task role is separate and is not created by this module (it depends on what the task itself needs, e.g. secrets-store's read_access_policy_json)."
  value       = aws_iam_role.instance.arn
}
