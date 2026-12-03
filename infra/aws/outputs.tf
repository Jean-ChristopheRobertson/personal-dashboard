output "instance_id" {
  description = "EC2 instance ID for Systems Manager access."
  value       = aws_instance.dashboard.id
}

output "aws_region" {
  description = "Region containing the EC2 instance."
  value       = var.aws_region
}

output "ecr_registry_url" {
  description = "Private ECR registry URL for the dashboard images."
  value       = "${data.aws_caller_identity.current.account_id}.dkr.ecr.${var.aws_region}.amazonaws.com"
}

output "ecr_repository_prefix" {
  description = "Prefix used by the dashboard ECR repositories."
  value       = var.project_name
}

output "github_ecr_publish_role_arn" {
  description = "IAM role GitHub Actions assumes to publish images from main."
  value       = aws_iam_role.github_ecr_publish.arn
}

output "instance_public_ip" {
  description = "Public IPv4 address used by the DuckDNS hostname."
  value       = aws_instance.dashboard.public_ip
}

output "ssm_start_session_command" {
  description = "Run this with the AWS CLI and Session Manager plugin to open a shell."
  value       = "aws ssm start-session --target ${aws_instance.dashboard.id} --region ${var.aws_region}"
}
