output "instance_id" {
  description = "EC2 instance ID for Systems Manager access."
  value       = aws_instance.dashboard.id
}

output "aws_region" {
  description = "Region containing the EC2 instance."
  value       = var.aws_region
}

output "instance_public_ip" {
  description = "Public IPv4 address used by the DuckDNS hostname."
  value       = aws_instance.dashboard.public_ip
}

output "ssm_start_session_command" {
  description = "Run this with the AWS CLI and Session Manager plugin to open a shell."
  value       = "aws ssm start-session --target ${aws_instance.dashboard.id} --region ${var.aws_region}"
}
