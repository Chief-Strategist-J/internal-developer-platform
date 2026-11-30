variable "project_id" {
  type = string
}

variable "region" {
  type = string
}

variable "environment" {
  type = string
}

variable "app_name" {
  type = string
}

variable "billing_account_id" {
  type    = string
  default = ""
}

variable "billing_export_location" {
  type    = string
  default = "US"
}
