variable "aws_region" {
  description = "AWS region for the dashboard host."
  type        = string
  default     = "ca-central-1"
}

variable "project_name" {
  description = "Prefix used for AWS resource names and tags."
  type        = string
  default     = "personal-dashboard"
}

variable "github_repository" {
  description = "GitHub owner/repository permitted to publish production images from main."
  type        = string
  default     = "Jean-ChristopheRobertson/personal-dashboard"
}

variable "github_repository_owner_id" {
  description = "Immutable GitHub owner ID used in the Actions OIDC subject."
  type        = string
  default     = "35150425"
}

variable "github_repository_id" {
  description = "Immutable GitHub repository ID used in the Actions OIDC subject."
  type        = string
  default     = "1463133588"
}

variable "instance_type" {
  description = "EC2 instance type. t3.medium provides 2 vCPUs and 4 GiB RAM."
  type        = string
  default     = "t3.medium"
}

variable "root_volume_size_gib" {
  description = "Encrypted EC2 root disk size in GiB."
  type        = number
  default     = 40

  validation {
    condition     = var.root_volume_size_gib >= 30
    error_message = "Use at least 30 GiB for the OS, containers, and PostgreSQL data."
  }
}
